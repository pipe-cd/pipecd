// Copyright 2026 The PipeCD Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"go.uber.org/zap"
)

type lambdaAPI interface {
	GetFunction(ctx context.Context, params *lambda.GetFunctionInput, optFns ...func(*lambda.Options)) (*lambda.GetFunctionOutput, error)
	CreateFunction(ctx context.Context, params *lambda.CreateFunctionInput, optFns ...func(*lambda.Options)) (*lambda.CreateFunctionOutput, error)
	UpdateFunctionConfiguration(ctx context.Context, params *lambda.UpdateFunctionConfigurationInput, optFns ...func(*lambda.Options)) (*lambda.UpdateFunctionConfigurationOutput, error)
	UpdateFunctionCode(ctx context.Context, params *lambda.UpdateFunctionCodeInput, optFns ...func(*lambda.Options)) (*lambda.UpdateFunctionCodeOutput, error)
	PublishVersion(ctx context.Context, params *lambda.PublishVersionInput, optFns ...func(*lambda.Options)) (*lambda.PublishVersionOutput, error)
	ListFunctions(ctx context.Context, params *lambda.ListFunctionsInput, optFns ...func(*lambda.Options)) (*lambda.ListFunctionsOutput, error)
	GetAlias(ctx context.Context, params *lambda.GetAliasInput, optFns ...func(*lambda.Options)) (*lambda.GetAliasOutput, error)
	CreateAlias(ctx context.Context, params *lambda.CreateAliasInput, optFns ...func(*lambda.Options)) (*lambda.CreateAliasOutput, error)
	UpdateAlias(ctx context.Context, params *lambda.UpdateAliasInput, optFns ...func(*lambda.Options)) (*lambda.UpdateAliasOutput, error)
	TagResource(ctx context.Context, params *lambda.TagResourceInput, optFns ...func(*lambda.Options)) (*lambda.TagResourceOutput, error)
	UntagResource(ctx context.Context, params *lambda.UntagResourceInput, optFns ...func(*lambda.Options)) (*lambda.UntagResourceOutput, error)
}

type client struct {
	client        lambdaAPI
	logger        *zap.Logger
	retryInterval time.Duration
}

func newClient(region, profile, credentialsFile, roleARN, tokenPath string, logger *zap.Logger) (*client, error) {
	if logger == nil {
		logger = zap.NewNop()
	}

	cfg, err := buildAWSConfig(context.Background(), region, profile, credentialsFile, roleARN, tokenPath)
	if err != nil {
		return nil, err
	}

	return &client{
		client:        lambda.NewFromConfig(cfg),
		logger:        logger.Named("lambda"),
		retryInterval: RetryIntervalDuration,
	}, nil
}

func buildAWSConfig(ctx context.Context, region, profile, credentialsFile, roleARN, tokenPath string) (aws.Config, error) {
	if region == "" {
		return aws.Config{}, fmt.Errorf("region is required field")
	}

	optFns := []func(*config.LoadOptions) error{config.WithRegion(region)}
	if credentialsFile != "" {
		optFns = append(optFns, config.WithSharedCredentialsFiles([]string{credentialsFile}))
	}
	if profile != "" {
		optFns = append(optFns, config.WithSharedConfigProfile(profile))
	}

	cfg, err := config.LoadDefaultConfig(ctx, optFns...)
	if err != nil {
		return aws.Config{}, fmt.Errorf("failed to load config to create lambda client: %w", err)
	}

	// Explicitly install a cached STS web-identity credentials provider when both roleARN and tokenFile
	// are configured, instead of relying on AWS_WEB_IDENTITY_TOKEN_FILE / AWS_ROLE_ARN env vars.
	if tokenPath != "" && roleARN != "" {
		stsClient := sts.NewFromConfig(cfg)
		cfg.Credentials = aws.NewCredentialsCache(
			stscreds.NewWebIdentityRoleProvider(stsClient, roleARN, stscreds.IdentityTokenFile(tokenPath)),
		)
	}

	return cfg, nil
}

func (c *client) IsFunctionExist(ctx context.Context, name string) (bool, error) {
	input := &lambda.GetFunctionInput{
		FunctionName: aws.String(name),
	}
	if _, err := c.client.GetFunction(ctx, input); err != nil {
		if _, ok := errors.AsType[*types.ResourceNotFoundException](err); ok {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (c *client) CreateFunction(ctx context.Context, fm FunctionManifest) error {
	input := buildCreateFunctionInput(fm)
	if fm.Spec.ImageURI != "" {
		input.PackageType = types.PackageTypeImage
		input.Code = &types.FunctionCode{
			ImageUri: aws.String(fm.Spec.ImageURI),
		}
	}
	if fm.Spec.S3Bucket != "" {
		input.PackageType = types.PackageTypeZip
		input.Code = &types.FunctionCode{
			S3Bucket:        aws.String(fm.Spec.S3Bucket),
			S3Key:           aws.String(fm.Spec.S3Key),
			S3ObjectVersion: aws.String(fm.Spec.S3ObjectVersion),
		}
		input.Handler = aws.String(fm.Spec.Handler)
		input.Runtime = types.Runtime(fm.Spec.Runtime)
	}
	if _, err := c.client.CreateFunction(ctx, input); err != nil {
		return fmt.Errorf("failed to create Lambda function %s: %w", fm.Spec.Name, err)
	}
	return nil
}

func (c *client) CreateFunctionFromSource(ctx context.Context, fm FunctionManifest, zip io.Reader) error {
	data, err := io.ReadAll(zip)
	if err != nil {
		return err
	}

	input := buildCreateFunctionInput(fm)
	input.PackageType = types.PackageTypeZip
	input.Code = &types.FunctionCode{
		ZipFile: data,
	}
	input.Handler = aws.String(fm.Spec.Handler)
	input.Runtime = types.Runtime(fm.Spec.Runtime)

	if _, err = c.client.CreateFunction(ctx, input); err != nil {
		return fmt.Errorf("failed to create Lambda function %s: %w", fm.Spec.Name, err)
	}
	return nil
}

func buildCreateFunctionInput(fm FunctionManifest) *lambda.CreateFunctionInput {
	input := &lambda.CreateFunctionInput{
		FunctionName: aws.String(fm.Spec.Name),
		Role:         aws.String(fm.Spec.Role),
		MemorySize:   aws.Int32(fm.Spec.Memory),
		Timeout:      aws.Int32(fm.Spec.Timeout),
		Tags:         fm.Spec.Tags,
		Environment: &types.Environment{
			Variables: fm.Spec.Environments,
		},
		Layers:        fm.Spec.Layers,
		Architectures: toArchitectures(fm.Spec.Architectures),
	}
	if fm.Spec.EphemeralStorage != nil {
		input.EphemeralStorage = &types.EphemeralStorage{
			Size: aws.Int32(fm.Spec.EphemeralStorage.Size),
		}
	}
	if fm.Spec.VPCConfig != nil {
		input.VpcConfig = &types.VpcConfig{
			SecurityGroupIds: fm.Spec.VPCConfig.SecurityGroupIDs,
			SubnetIds:        fm.Spec.VPCConfig.SubnetIDs,
		}
	}
	return input
}

func toArchitectures(archs []Architecture) []types.Architecture {
	if len(archs) == 0 {
		return nil
	}
	out := make([]types.Architecture, 0, len(archs))
	for _, arch := range archs {
		out = append(out, types.Architecture(arch.Name))
	}
	return out
}

func (c *client) UpdateFunction(ctx context.Context, fm FunctionManifest) error {
	// UpdateFunctionConfiguration must finish before UpdateFunctionCode to avoid ResourceConflictException.
	if err := c.updateFunctionConfiguration(ctx, fm); err != nil {
		return err
	}

	codeInput := &lambda.UpdateFunctionCodeInput{
		FunctionName:  aws.String(fm.Spec.Name),
		Architectures: toArchitectures(fm.Spec.Architectures),
	}
	if fm.Spec.ImageURI != "" {
		codeInput.ImageUri = aws.String(fm.Spec.ImageURI)
	}
	if fm.Spec.S3Bucket != "" {
		codeInput.S3Bucket = aws.String(fm.Spec.S3Bucket)
		codeInput.S3Key = aws.String(fm.Spec.S3Key)
		codeInput.S3ObjectVersion = aws.String(fm.Spec.S3ObjectVersion)
	}
	if _, err := c.client.UpdateFunctionCode(ctx, codeInput); err != nil {
		return fmt.Errorf("failed to update function code for Lambda function %s: %w", fm.Spec.Name, err)
	}

	return c.updateTagsConfig(ctx, fm)
}

func (c *client) UpdateFunctionFromSource(ctx context.Context, fm FunctionManifest, zip io.Reader) error {
	if err := c.updateFunctionConfiguration(ctx, fm); err != nil {
		return err
	}

	data, err := io.ReadAll(zip)
	if err != nil {
		return err
	}

	codeInput := &lambda.UpdateFunctionCodeInput{
		FunctionName:  aws.String(fm.Spec.Name),
		ZipFile:       data,
		Architectures: toArchitectures(fm.Spec.Architectures),
	}
	if _, err = c.client.UpdateFunctionCode(ctx, codeInput); err != nil {
		return fmt.Errorf("failed to update function code for Lambda function %s: %w", fm.Spec.Name, err)
	}

	return c.updateTagsConfig(ctx, fm)
}

func (c *client) updateFunctionConfiguration(ctx context.Context, fm FunctionManifest) error {
	envVars := fm.Spec.Environments
	if envVars == nil {
		envVars = map[string]string{}
	}

	configInput := &lambda.UpdateFunctionConfigurationInput{
		FunctionName: aws.String(fm.Spec.Name),
		Role:         aws.String(fm.Spec.Role),
		MemorySize:   aws.Int32(fm.Spec.Memory),
		Timeout:      aws.Int32(fm.Spec.Timeout),
		Runtime:      types.Runtime(fm.Spec.Runtime),
		Environment: &types.Environment{
			Variables: envVars,
		},
	}
	// Send an explicit empty slice for ZIP functions so removing all layers in the manifest
	// clears existing layers instead of omitting the field.
	if fm.Spec.ImageURI == "" {
		if len(fm.Spec.Layers) == 0 {
			configInput.Layers = []string{}
		} else {
			configInput.Layers = fm.Spec.Layers
		}
	}
	if fm.Spec.Handler != "" {
		configInput.Handler = aws.String(fm.Spec.Handler)
	}
	if fm.Spec.EphemeralStorage != nil {
		configInput.EphemeralStorage = &types.EphemeralStorage{
			Size: aws.Int32(fm.Spec.EphemeralStorage.Size),
		}
	}
	// Send explicit empty lists when vpcConfig is omitted so AWS detaches any previous VPC.
	sgIDs := []string{}
	subnetIDs := []string{}
	if fm.Spec.VPCConfig != nil {
		if len(fm.Spec.VPCConfig.SecurityGroupIDs) > 0 {
			sgIDs = fm.Spec.VPCConfig.SecurityGroupIDs
		}
		if len(fm.Spec.VPCConfig.SubnetIDs) > 0 {
			subnetIDs = fm.Spec.VPCConfig.SubnetIDs
		}
	}
	configInput.VpcConfig = &types.VpcConfig{
		SecurityGroupIds: sgIDs,
		SubnetIds:        subnetIDs,
	}

	err := retryDo(ctx, RequestRetryTime, c.retryInterval, func() error {
		if _, err := c.client.UpdateFunctionConfiguration(ctx, configInput); err != nil {
			c.logger.Error("Failed to update function configuration", zap.Error(err))
			return err
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to update configuration for Lambda function %s: %w", fm.Spec.Name, err)
	}

	getInput := &lambda.GetFunctionInput{
		FunctionName: aws.String(fm.Spec.Name),
	}
	return retryDo(ctx, RequestRetryTime, c.retryInterval, func() error {
		output, err := c.client.GetFunction(ctx, getInput)
		if err != nil {
			return err
		}
		if output.Configuration.LastUpdateStatus != types.LastUpdateStatusSuccessful {
			return fmt.Errorf("failed to update Lambda function %s, status code %v, error reason %s",
				fm.Spec.Name, output.Configuration.LastUpdateStatus, aws.ToString(output.Configuration.LastUpdateStatusReason))
		}
		return nil
	})
}

func (c *client) PublishFunction(ctx context.Context, fm FunctionManifest) (string, error) {
	input := &lambda.PublishVersionInput{
		FunctionName: aws.String(fm.Spec.Name),
	}
	cfg, err := c.client.PublishVersion(ctx, input)
	if err != nil {
		return "", fmt.Errorf("failed to publish new version for Lambda function %s: %w", fm.Spec.Name, err)
	}
	return aws.ToString(cfg.Version), nil
}

func (c *client) ListFunctions(ctx context.Context) ([]types.FunctionConfiguration, error) {
	input := &lambda.ListFunctionsInput{
		MaxItems: aws.Int32(50),
	}
	funcs := []types.FunctionConfiguration{}
	for {
		output, err := c.client.ListFunctions(ctx, input)
		if err != nil {
			return nil, fmt.Errorf("failed to list functions: %w", err)
		}
		funcs = append(funcs, output.Functions...)

		if output.NextMarker == nil {
			return funcs, nil
		}
		input.Marker = output.NextMarker
	}
}

func (c *client) GetFunction(ctx context.Context, functionName string) (*lambda.GetFunctionOutput, error) {
	input := &lambda.GetFunctionInput{
		FunctionName: aws.String(functionName),
	}
	output, err := c.client.GetFunction(ctx, input)
	if err != nil {
		if _, ok := errors.AsType[*types.ResourceNotFoundException](err); ok {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get function %s: %w", functionName, err)
	}
	return output, nil
}

// GetTrafficConfig returns ErrNotFound if the PipeCD-managed alias does not exist yet.
func (c *client) GetTrafficConfig(ctx context.Context, fm FunctionManifest) (RoutingTrafficConfig, error) {
	input := &lambda.GetAliasInput{
		FunctionName: aws.String(fm.Spec.Name),
		Name:         aws.String(DefaultAliasName),
	}

	cfg, err := c.client.GetAlias(ctx, input)
	if err != nil {
		if _, ok := errors.AsType[*types.ResourceNotFoundException](err); ok {
			return nil, ErrNotFound
		}
		return nil, err
	}

	routingTrafficCfg := make(RoutingTrafficConfig)
	if cfg.RoutingConfig == nil || len(cfg.RoutingConfig.AdditionalVersionWeights) == 0 {
		routingTrafficCfg[TrafficPrimaryVersionKeyName] = VersionTraffic{
			Version: aws.ToString(cfg.FunctionVersion),
			Percent: 100,
		}
		return routingTrafficCfg, nil
	}

	var secondaryVersionTraffic float64
	for version, weight := range cfg.RoutingConfig.AdditionalVersionWeights {
		secondaryVersionTraffic = percentageToPercent(weight)
		routingTrafficCfg[TrafficSecondaryVersionKeyName] = VersionTraffic{
			Version: version,
			Percent: secondaryVersionTraffic,
		}
	}
	routingTrafficCfg[TrafficPrimaryVersionKeyName] = VersionTraffic{
		Version: aws.ToString(cfg.FunctionVersion),
		Percent: 100 - secondaryVersionTraffic,
	}

	return routingTrafficCfg, nil
}

func (c *client) CreateTrafficConfig(ctx context.Context, fm FunctionManifest, version string) error {
	input := &lambda.CreateAliasInput{
		FunctionName:    aws.String(fm.Spec.Name),
		FunctionVersion: aws.String(version),
		Name:            aws.String(DefaultAliasName),
	}
	if _, err := c.client.CreateAlias(ctx, input); err != nil {
		return fmt.Errorf("failed to create traffic config for Lambda function %s: %w", fm.Spec.Name, err)
	}
	return nil
}

func (c *client) UpdateTrafficConfig(ctx context.Context, fm FunctionManifest, routingTraffic RoutingTrafficConfig) error {
	primary, ok := routingTraffic[TrafficPrimaryVersionKeyName]
	if !ok {
		return fmt.Errorf("invalid routing traffic configuration given: primary version not found")
	}

	input := &lambda.UpdateAliasInput{
		FunctionName:    aws.String(fm.Spec.Name),
		Name:            aws.String(DefaultAliasName),
		FunctionVersion: aws.String(primary.Version),
	}

	if secondary, ok := routingTraffic[TrafficSecondaryVersionKeyName]; ok {
		input.RoutingConfig = &types.AliasRoutingConfiguration{
			AdditionalVersionWeights: map[string]float64{
				secondary.Version: percentToPercentage(secondary.Percent),
			},
		}
	}

	if _, err := c.client.UpdateAlias(ctx, input); err != nil {
		return fmt.Errorf("failed to update traffic config for Lambda function %s: %w", fm.Spec.Name, err)
	}
	return nil
}

func (c *client) updateTagsConfig(ctx context.Context, fm FunctionManifest) error {
	getFuncInput := &lambda.GetFunctionInput{
		FunctionName: aws.String(fm.Spec.Name),
	}
	output, err := c.client.GetFunction(ctx, getFuncInput)
	if err != nil {
		return fmt.Errorf("error occurred on list tags of Lambda function %s: %w", fm.Spec.Name, err)
	}

	functionArn := aws.ToString(output.Configuration.FunctionArn)
	currentTags := output.Tags
	if reflect.DeepEqual(currentTags, fm.Spec.Tags) {
		return nil
	}

	newDefinedTags, updatedTags, removedTags := makeFlowControlTagsMaps(currentTags, fm.Spec.Tags)

	if len(newDefinedTags) > 0 {
		if err := c.tagFunction(ctx, functionArn, newDefinedTags); err != nil {
			return fmt.Errorf("failed on add new defined tags to Lambda function %s: %w", fm.Spec.Name, err)
		}
	}

	if len(updatedTags) > 0 {
		if err := c.untagFunction(ctx, functionArn, updatedTags); err != nil {
			return fmt.Errorf("failed on update changed tags to Lambda function %s: %w", fm.Spec.Name, err)
		}
		if err := c.tagFunction(ctx, functionArn, updatedTags); err != nil {
			return fmt.Errorf("failed on update changed tags to Lambda function %s: %w", fm.Spec.Name, err)
		}
	}

	if len(removedTags) > 0 {
		if err := c.untagFunction(ctx, functionArn, removedTags); err != nil {
			return fmt.Errorf("failed on remove tags for Lambda function %s: %w", fm.Spec.Name, err)
		}
	}

	return nil
}

func (c *client) tagFunction(ctx context.Context, functionArn string, tags map[string]string) error {
	tagInput := &lambda.TagResourceInput{
		Resource: aws.String(functionArn),
		Tags:     tags,
	}
	_, err := c.client.TagResource(ctx, tagInput)
	return err
}

func (c *client) untagFunction(ctx context.Context, functionArn string, tags map[string]string) error {
	tagKeys := make([]string, 0, len(tags))
	for k := range tags {
		tagKeys = append(tagKeys, k)
	}
	untagInput := &lambda.UntagResourceInput{
		Resource: aws.String(functionArn),
		TagKeys:  tagKeys,
	}
	_, err := c.client.UntagResource(ctx, untagInput)
	return err
}

func makeFlowControlTagsMaps(remoteTags, definedTags map[string]string) (newDefinedTags, updatedTags, removedTags map[string]string) {
	newDefinedTags = make(map[string]string)
	updatedTags = make(map[string]string)
	removedTags = make(map[string]string)
	for k, v := range definedTags {
		val, ok := remoteTags[k]
		if !ok {
			newDefinedTags[k] = v
			continue
		}
		if val != v {
			updatedTags[k] = v
		}
	}
	for k, v := range remoteTags {
		if _, ok := definedTags[k]; !ok {
			removedTags[k] = v
		}
	}
	return newDefinedTags, updatedTags, removedTags
}

func percentToPercentage(in float64) float64 {
	return in / 100.0
}

func percentageToPercent(in float64) float64 {
	return in * 100
}

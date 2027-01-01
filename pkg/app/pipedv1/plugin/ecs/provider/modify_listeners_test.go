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
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type elbHTTPClientFunc func(*http.Request) (*http.Response, error)

func (f elbHTTPClientFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestClientModifyListeners(t *testing.T) {
	t.Parallel()

	const (
		listenerARN     = "arn:aws:elasticloadbalancing:us-east-1:123456789012:listener/app/example/abc/def"
		matchingRuleARN = "arn:aws:elasticloadbalancing:us-east-1:123456789012:listener-rule/app/example/abc/def/1"
		otherRuleARN    = "arn:aws:elasticloadbalancing:us-east-1:123456789012:listener-rule/app/example/abc/def/2"
		defaultRuleARN  = "arn:aws:elasticloadbalancing:us-east-1:123456789012:listener-rule/app/example/abc/def/default"
		primaryTG       = "arn:aws:elasticloadbalancing:us-east-1:123456789012:targetgroup/primary/111"
		canaryTG        = "arn:aws:elasticloadbalancing:us-east-1:123456789012:targetgroup/canary/222"
		otherTG         = "arn:aws:elasticloadbalancing:us-east-1:123456789012:targetgroup/other/333"
	)

	forwardActionXML := func(tg1, tg2 string) string {
		if tg2 == "" {
			return fmt.Sprintf(`<member>
				<Type>forward</Type>
				<Order>1</Order>
				<ForwardConfig>
					<TargetGroups>
						<member><TargetGroupArn>%s</TargetGroupArn><Weight>100</Weight></member>
					</TargetGroups>
				</ForwardConfig>
			</member>`, tg1)
		}
		return fmt.Sprintf(`<member>
			<Type>forward</Type>
			<Order>1</Order>
			<ForwardConfig>
				<TargetGroups>
					<member><TargetGroupArn>%s</TargetGroupArn><Weight>100</Weight></member>
					<member><TargetGroupArn>%s</TargetGroupArn><Weight>0</Weight></member>
				</TargetGroups>
			</ForwardConfig>
		</member>`, tg1, tg2)
	}

	fixedResponseActionXML := `<member>
		<Type>fixed-response</Type>
		<Order>1</Order>
		<FixedResponseConfig>
			<StatusCode>404</StatusCode>
			<ContentType>text/plain</ContentType>
			<MessageBody>not found</MessageBody>
		</FixedResponseConfig>
	</member>`

	describeRulesResponse := func(rulesXML string) string {
		return fmt.Sprintf(`<DescribeRulesResponse xmlns="http://elasticloadbalancing.amazonaws.com/doc/2015-12-01/">
			<DescribeRulesResult>
				<Rules>%s</Rules>
			</DescribeRulesResult>
			<ResponseMetadata><RequestId>req-1</RequestId></ResponseMetadata>
		</DescribeRulesResponse>`, rulesXML)
	}

	type elbCall struct {
		action string
		target string
		form   url.Values
	}

	newTestClient := func(t *testing.T, rulesXML string) (*client, *[]elbCall) {
		t.Helper()
		var calls []elbCall
		elbClient := elasticloadbalancingv2.New(elasticloadbalancingv2.Options{
			Region:      "us-east-1",
			Credentials: aws.AnonymousCredentials{},
			HTTPClient: elbHTTPClientFunc(func(req *http.Request) (*http.Response, error) {
				bodyBytes, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				form, err := url.ParseQuery(string(bodyBytes))
				require.NoError(t, err)

				action := form.Get("Action")
				var respXML string
				switch action {
				case "DescribeRules":
					respXML = describeRulesResponse(rulesXML)
				case "ModifyRule":
					calls = append(calls, elbCall{action: action, target: form.Get("RuleArn"), form: form})
					respXML = `<ModifyRuleResponse xmlns="http://elasticloadbalancing.amazonaws.com/doc/2015-12-01/"><ModifyRuleResult><Rules/></ModifyRuleResult></ModifyRuleResponse>`
				case "ModifyListener":
					calls = append(calls, elbCall{action: action, target: form.Get("ListenerArn"), form: form})
					respXML = `<ModifyListenerResponse xmlns="http://elasticloadbalancing.amazonaws.com/doc/2015-12-01/"><ModifyListenerResult><Listeners/></ModifyListenerResult></ModifyListenerResponse>`
				default:
					t.Fatalf("unexpected ELB action: %s", action)
				}

				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/xml"}},
					Body:       io.NopCloser(strings.NewReader(respXML)),
				}, nil
			}),
		})
		return &client{elbClient: elbClient}, &calls
	}

	routingCfg := RoutingTrafficConfig{
		{TargetGroupArn: primaryTG, Weight: 70},
		{TargetGroupArn: canaryTG, Weight: 30},
	}

	t.Run("modifies only matching non-default rule", func(t *testing.T) {
		t.Parallel()

		rulesXML := fmt.Sprintf(`
			<member>
				<RuleArn>%s</RuleArn>
				<IsDefault>false</IsDefault>
				<Actions>%s</Actions>
			</member>
			<member>
				<RuleArn>%s</RuleArn>
				<IsDefault>false</IsDefault>
				<Actions>%s</Actions>
			</member>
			<member>
				<RuleArn>%s</RuleArn>
				<IsDefault>true</IsDefault>
				<Actions>%s</Actions>
			</member>`,
			matchingRuleARN, forwardActionXML(primaryTG, canaryTG),
			otherRuleARN, forwardActionXML(otherTG, ""),
			defaultRuleARN, fixedResponseActionXML,
		)

		c, calls := newTestClient(t, rulesXML)
		got, err := c.ModifyListeners(t.Context(), []string{listenerARN}, routingCfg)
		require.NoError(t, err)
		assert.Equal(t, []string{matchingRuleARN}, got)
		require.Len(t, *calls, 1)
		assert.Equal(t, "ModifyRule", (*calls)[0].action)
		assert.Equal(t, matchingRuleARN, (*calls)[0].target)
		assert.Equal(t, "70", (*calls)[0].form.Get("Actions.member.1.ForwardConfig.TargetGroups.member.1.Weight"))
		assert.Equal(t, "30", (*calls)[0].form.Get("Actions.member.1.ForwardConfig.TargetGroups.member.2.Weight"))
	})

	t.Run("modifies only matching default rule", func(t *testing.T) {
		t.Parallel()

		rulesXML := fmt.Sprintf(`
			<member>
				<RuleArn>%s</RuleArn>
				<IsDefault>false</IsDefault>
				<Actions>%s</Actions>
			</member>
			<member>
				<RuleArn>%s</RuleArn>
				<IsDefault>true</IsDefault>
				<Actions>%s</Actions>
			</member>`,
			otherRuleARN, forwardActionXML(otherTG, ""),
			defaultRuleARN, forwardActionXML(primaryTG, canaryTG),
		)

		c, calls := newTestClient(t, rulesXML)
		got, err := c.ModifyListeners(t.Context(), []string{listenerARN}, routingCfg)
		require.NoError(t, err)
		assert.Equal(t, []string{fmt.Sprintf("default rule of listener %s", listenerARN)}, got)
		require.Len(t, *calls, 1)
		assert.Equal(t, "ModifyListener", (*calls)[0].action)
		assert.Equal(t, listenerARN, (*calls)[0].target)
		assert.Equal(t, "70", (*calls)[0].form.Get("DefaultActions.member.1.ForwardConfig.TargetGroups.member.1.Weight"))
		assert.Equal(t, "30", (*calls)[0].form.Get("DefaultActions.member.1.ForwardConfig.TargetGroups.member.2.Weight"))
	})

	t.Run("skips listener when no rule matches", func(t *testing.T) {
		t.Parallel()

		rulesXML := fmt.Sprintf(`
			<member>
				<RuleArn>%s</RuleArn>
				<IsDefault>false</IsDefault>
				<Actions>%s</Actions>
			</member>
			<member>
				<RuleArn>%s</RuleArn>
				<IsDefault>true</IsDefault>
				<Actions>%s</Actions>
			</member>`,
			otherRuleARN, forwardActionXML(otherTG, ""),
			defaultRuleARN, fixedResponseActionXML,
		)

		c, calls := newTestClient(t, rulesXML)
		got, err := c.ModifyListeners(t.Context(), []string{listenerARN}, routingCfg)
		require.NoError(t, err)
		assert.Empty(t, got)
		assert.Empty(t, *calls)
	})
}

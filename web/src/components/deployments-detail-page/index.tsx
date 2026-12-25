import { Box } from "@mui/material";
import { FC, memo, useCallback, useEffect, useMemo, useState } from "react";
import { useParams } from "react-router-dom";
import { DeploymentDetail } from "./deployment-detail";
import { LogViewer } from "./log-viewer";
import { Pipeline } from "./pipeline";
import { Deployment, StageStatus } from "pipecd/web/model/deployment_pb";
import { useGetDeploymentById } from "~/queries/deployment/use-get-deployment-by-id";
import { useGetStageLogs } from "~/queries/stage-logs/use-get-stage-logs";
import { isDeploymentRunning } from "~/utils/is-deployment-running";
import { findDefaultActiveStageInDeployment } from "~/utils/find-default-active-stage-in-deployment";

const DEPLOYMENT_FETCH_INTERVAL = 4000;
const LOG_FETCH_INTERVAL = 2000;

export type ActiveStageInfo = {
  stageId: string;
  deploymentId: string;
  name: string;
} | null;

type ManualStageSelection = {
  deploymentId: string;
  stageInfo: ActiveStageInfo;
} | null;

export const DeploymentDetailPage: FC = memo(function DeploymentDetailPage() {
  const [manualSelection, setManualSelection] = useState<ManualStageSelection>(
    null
  );
  const { deploymentId } = useParams<{ deploymentId: string }>();

  const { data: deployment } = useGetDeploymentById(
    { deploymentId: deploymentId ?? "" },
    {
      enabled: !!deploymentId,
      refetchInterval: (data) => {
        return isDeploymentRunning(data?.status)
          ? DEPLOYMENT_FETCH_INTERVAL
          : false;
      },
    }
  );

  const defaultActiveStageInfo = useMemo<ActiveStageInfo>(() => {
    const defaultActiveStage = findDefaultActiveStageInDeployment(deployment);
    if (!defaultActiveStage || !deployment) {
      return null;
    }
    return {
      deploymentId: deployment.id ?? "",
      stageId: defaultActiveStage.id,
      name: defaultActiveStage.name,
    };
  }, [deployment]);

  const activeStageInfo: ActiveStageInfo =
    manualSelection && manualSelection.deploymentId === deploymentId
      ? manualSelection.stageInfo
      : defaultActiveStageInfo;

  const activeStage = useMemo(() => {
    return (
      deployment?.stagesList.find((s) => s.id === activeStageInfo?.stageId) ??
      null
    );
  }, [deployment, activeStageInfo]);

  const { data: stageLogs } = useGetStageLogs(
    {
      deployment: deployment ?? ({} as Deployment.AsObject),
      offsetIndex: 0,
      retriedCount: 0,
      stageId: activeStageInfo?.stageId ?? "",
    },
    {
      refetchInterval: () => {
        return !!activeStageInfo && isDeploymentRunning(deployment?.status)
          ? LOG_FETCH_INTERVAL
          : false;
      },
      enabled:
        !!deployment &&
        !!activeStage &&
        activeStage.status !== StageStatus.STAGE_NOT_STARTED_YET,
      placeholderData: {
        stageId: activeStageInfo?.stageId ?? "",
        deploymentId: deployment?.id ?? "",
        logBlocks: [],
      },
    }
  );

  const changeActiveStage = useCallback(
    (info: ActiveStageInfo) => {
      if (!deploymentId) {
        return;
      }
      if (
        info &&
        defaultActiveStageInfo &&
        info.stageId === defaultActiveStageInfo.stageId &&
        info.deploymentId === defaultActiveStageInfo.deploymentId
      ) {
        setManualSelection(null);
        return;
      }
      setManualSelection({
        deploymentId,
        stageInfo: info,
      });
    },
    [deploymentId, defaultActiveStageInfo]
  );

  // Reset manual selection when navigating to a different deployment.
  useEffect(() => {
    setManualSelection(null);
  }, [deploymentId]);

  return (
    <Box
      sx={{
        display: "flex",
        flexDirection: "column",
        alignItems: "stretch",
        flex: 1,
        overflow: "auto",
      }}
    >
      <Box
        sx={{
          flex: 1,
        }}
      >
        <DeploymentDetail
          deploymentId={deploymentId ?? ""}
          deployment={deployment}
        />
        <Pipeline
          deployment={deployment}
          activeStageInfo={activeStageInfo}
          defaultActiveStageId={defaultActiveStageInfo?.stageId}
          changeActiveStage={changeActiveStage}
        />
      </Box>
      <LogViewer
        stageLog={stageLogs}
        changeActiveStage={changeActiveStage}
        activeStage={activeStage}
      />
    </Box>
  );
});

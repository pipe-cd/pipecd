import {
  useQuery,
  UseQueryOptions,
  UseQueryResult,
} from "@tanstack/react-query";
import { StatusCode } from "grpc-web";
import { getApplicationLiveState } from "~/api/applications";
import { ApplicationLiveStateSnapshot } from "~~/model/application_live_state_pb";

export type ApplicationLiveState = Required<
  ApplicationLiveStateSnapshot.AsObject
>;

export const useGetApplicationStateById = (
  applicationId: string,
  options?: UseQueryOptions<ApplicationLiveState | null>
): UseQueryResult<ApplicationLiveState | null> => {
  return useQuery({
    queryKey: ["application", "applicationLiveState", { applicationId }],
    queryFn: async () => {
      try {
        const { snapshot } = await getApplicationLiveState({
          applicationId,
        });
        return snapshot
          ? ((snapshot as unknown) as ApplicationLiveState)
          : null;
      } catch (err) {
        // NOT_FOUND is expected before piped reports the first live state snapshot.
        if (
          err &&
          typeof err === "object" &&
          "code" in err &&
          err.code === StatusCode.NOT_FOUND
        ) {
          return null;
        }
        throw err;
      }
    },
    ...options,
  });
};

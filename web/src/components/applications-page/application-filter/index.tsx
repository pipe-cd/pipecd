import { Box, FormControl, InputLabel, MenuItem, Select } from "@mui/material";
import { FC, memo, useMemo } from "react";
import { FilterView } from "~/components/filter-view";
import LabelAutoComplete from "~/components/label-auto-complete";
import { APPLICATION_KIND_TEXT } from "~/constants/application-kind";
import { APPLICATION_SYNC_STATUS_TEXT } from "~/constants/application-sync-status-text";
import { ApplicationAutocomplete } from "./application-autocomplete";
import { PipedSelect } from "./piped-select";
import {
  Application,
  ApplicationKind,
  ApplicationKindKey,
  ApplicationSyncStatus,
  ApplicationSyncStatusKey,
} from "~/types/applications";
import {
  ApplicationsFilterOptions,
  useGetApplications,
} from "~/queries/applications/use-get-applications";

export interface ApplicationFilterProps {
  applications: Application.AsObject[];
  options: ApplicationsFilterOptions;
  onChange: (options: ApplicationsFilterOptions) => void;
  onClear: () => void;
}

const ALL_VALUE = "ALL";
const EMPTY_LABELS: string[] = [];

export const ApplicationFilter: FC<ApplicationFilterProps> = memo(
  function ApplicationFilter({ options, onChange, onClear, applications }) {
    const handleUpdateFilterValue = (
      optionPart: Partial<ApplicationsFilterOptions>
    ): void => {
      onChange({ ...options, ...optionPart });
    };

    const { data: unfilteredApplications = [] } = useGetApplications();

    const allLabels = useMemo(() => {
      const labels = new Set<string>();
      [...unfilteredApplications, ...applications]
        .filter((app) => app.labelsMap.length > 0)
        .forEach((app) => {
          app.labelsMap.forEach((label) => {
            labels.add(`${label[0]}:${label[1]}`);
          });
        });
      return Array.from(labels).sort();
    }, [applications, unfilteredApplications]);

    const selectedLabels = useMemo(() => options.labels ?? EMPTY_LABELS, [
      options.labels,
    ]);

    return (
      <FilterView onClear={onClear}>
        <Box
          sx={{
            mt: 4,
          }}
        >
          <ApplicationAutocomplete
            value={options.name ?? null}
            onChange={(value) => handleUpdateFilterValue({ name: value })}
          />
        </Box>
        <FormControl fullWidth sx={{ mt: 4 }} variant="outlined">
          <InputLabel id="filter-piped">Piped</InputLabel>
          <PipedSelect
            value={options.pipedId ?? ""}
            onChange={(value) => handleUpdateFilterValue({ pipedId: value })}
          />
        </FormControl>
        <FormControl fullWidth sx={{ mt: 4 }} variant="outlined">
          <InputLabel id="filter-kind">Kind</InputLabel>
          <Select
            labelId="filter-kind"
            id="filter-kind"
            value={options.kind ?? ALL_VALUE}
            label="Kind"
            fullWidth
            onChange={(e) => {
              handleUpdateFilterValue({
                kind:
                  e.target.value === ALL_VALUE
                    ? undefined
                    : (e.target.value as string),
              });
            }}
          >
            <MenuItem value={ALL_VALUE}>
              <em>All</em>
            </MenuItem>

            {Object.keys(ApplicationKind).map((key) => (
              <MenuItem
                value={ApplicationKind[key as ApplicationKindKey]}
                key={`status-${key}`}
              >
                {
                  APPLICATION_KIND_TEXT[
                    ApplicationKind[key as ApplicationKindKey]
                  ]
                }
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <FormControl fullWidth sx={{ mt: 4 }} variant="outlined">
          <InputLabel id="filter-sync-status">Sync Status</InputLabel>
          <Select
            labelId="filter-sync-status"
            id="filter-sync-status"
            value={options.syncStatus ?? ALL_VALUE}
            label="Sync Status"
            fullWidth
            onChange={(e) => {
              handleUpdateFilterValue({
                syncStatus:
                  e.target.value === ALL_VALUE
                    ? undefined
                    : (e.target.value as string),
              });
            }}
          >
            <MenuItem value={ALL_VALUE}>
              <em>All</em>
            </MenuItem>

            {Object.keys(ApplicationSyncStatus).map((key) => (
              <MenuItem
                value={ApplicationSyncStatus[key as ApplicationSyncStatusKey]}
                key={`sync-status-${key}`}
              >
                {
                  APPLICATION_SYNC_STATUS_TEXT[
                    ApplicationSyncStatus[key as ApplicationSyncStatusKey]
                  ]
                }
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <FormControl fullWidth sx={{ mt: 4 }} variant="outlined">
          <InputLabel id="filter-active-status">Active Status</InputLabel>
          <Select
            labelId="filter-active-status"
            id="filter-active-status"
            value={
              options.activeStatus === undefined
                ? ALL_VALUE
                : options.activeStatus
            }
            label="Active Status"
            fullWidth
            onChange={(e) => {
              handleUpdateFilterValue({
                activeStatus:
                  e.target.value === ALL_VALUE
                    ? undefined
                    : (e.target.value as string),
              });
            }}
          >
            <MenuItem value={ALL_VALUE}>
              <em>All</em>
            </MenuItem>
            <MenuItem value="enabled">Enabled</MenuItem>
            <MenuItem value="disabled">Disabled</MenuItem>
          </Select>
        </FormControl>
        <FormControl fullWidth sx={{ mt: 4 }} variant="outlined">
          <LabelAutoComplete
            value={selectedLabels}
            options={allLabels}
            onChange={(newLabels) => {
              handleUpdateFilterValue({
                labels: newLabels.length > 0 ? newLabels : undefined,
              });
            }}
          />
        </FormControl>
      </FilterView>
    );
  }
);

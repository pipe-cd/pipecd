import {
  FormControl,
  InputLabel,
  MenuItem,
  Select,
  TextField,
} from "@mui/material";
import Autocomplete from "@mui/material/Autocomplete";
import { FC, memo, useCallback, useEffect, useMemo, useState } from "react";
import { FilterView } from "~/components/filter-view";
import LabelAutoComplete from "~/components/label-auto-complete";
import { EVENT_STATE_TEXT } from "~/constants/event-status-text";
import { Event, EventStatus } from "pipecd/web/model/event_pb";
import {
  EventFilterOptions,
  EventStatusKey,
} from "~/queries/events/use-get-events-infinite";
import { sortedSet } from "~/utils/sorted-set";

const ALL_VALUE = "ALL";
const EMPTY_LABELS: string[] = [];

const collectEventLabels = (
  events: Event.AsObject[],
  existing: string[] = []
): string[] => {
  const labels = new Set<string>(existing);
  events.forEach((event) => {
    event.labelsMap.forEach(([key, val]) => {
      labels.add(`${key}:${val}`);
    });
  });
  return labels.size === existing.length ? existing : Array.from(labels).sort();
};

export interface EventFilterProps {
  events: Event.AsObject[];
  options: EventFilterOptions;
  onClear: () => void;
  onChange: (options: EventFilterOptions) => void;
}

export const EventFilter: FC<EventFilterProps> = memo(function EventFilter({
  events,
  options,
  onChange,
  onClear,
}) {
  const handleUpdateFilterValue = useCallback(
    (opts: Partial<EventFilterOptions>): void => {
      onChange({ ...options, ...opts });
    },
    [options, onChange]
  );

  const [allNames, setAllNames] = useState<string[]>(() =>
    sortedSet(events.map((event) => event.name))
  );

  const [allLabels, setAllLabels] = useState<string[]>(() =>
    collectEventLabels(events)
  );

  useEffect(() => {
    if (events.length === 0) return;

    setAllNames((prev) => {
      const next = sortedSet([...prev, ...events.map((event) => event.name)]);
      return next.length === prev.length ? prev : next;
    });

    setAllLabels((prev) => collectEventLabels(events, prev));
  }, [events]);

  const selectedLabels = useMemo(() => options.labels ?? EMPTY_LABELS, [
    options.labels,
  ]);

  return (
    <FilterView onClear={onClear}>
      <FormControl sx={{ width: "100%", mt: 4 }} variant="outlined">
        <Autocomplete
          autoHighlight
          freeSolo
          id="filter-event-name"
          noOptionsText="No selectable name"
          options={allNames}
          value={options.name || null}
          onChange={(_, newValue) => {
            handleUpdateFilterValue({
              name: newValue || undefined,
            });
          }}
          renderInput={(params) => (
            <TextField
              {...params}
              variant="outlined"
              label="Name"
              margin="dense"
              fullWidth
            />
          )}
        />
      </FormControl>

      <FormControl sx={{ width: "100%", mt: 4 }} variant="outlined">
        <InputLabel id="filter-event-status">Event Status</InputLabel>
        <Select
          labelId="filter-event-status"
          id="filter-event-status"
          value={options.status ?? ALL_VALUE}
          label="Event Status"
          fullWidth
          onChange={(e) => {
            handleUpdateFilterValue({
              status:
                e.target.value === ALL_VALUE ? undefined : `${e.target.value}`,
            });
          }}
        >
          <MenuItem value={ALL_VALUE}>
            <em>All</em>
          </MenuItem>

          {Object.keys(EventStatus).map((key) => (
            <MenuItem
              key={`event-status-${key}`}
              value={EventStatus[key as EventStatusKey]}
            >
              {EVENT_STATE_TEXT[EventStatus[key as EventStatusKey]]}
            </MenuItem>
          ))}
        </Select>
      </FormControl>

      <FormControl sx={{ width: "100%", mt: 4 }} variant="outlined">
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
});

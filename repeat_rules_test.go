package main

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	thingscloud "github.com/arthursoares/things-cloud-sdk"
)

// rule reads a repeat rule as Things Cloud writes it.
func rule(t *testing.T, raw string) thingscloud.RepeaterConfiguration {
	t.Helper()
	var r thingscloud.RepeaterConfiguration
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatalf("decode rule %s: %v", raw, err)
	}
	return r
}

// The rules below are a real account's, as Things Cloud has them, but for the
// yearly ones, the end date and those that can't be read.
func TestDescribeRepeat(t *testing.T) {
	tests := []struct {
		name string
		rule string
		want *RepeatOutput
	}{
		{
			name: "every 3 days after completion",
			rule: `{"ia":0,"rc":0,"fu":16,"fa":3,"of":[],"ed":64092211200,"rrv":4,"tp":1,"sr":1788134400}`,
			want: &RepeatOutput{Type: "after_completion", Every: 3, Unit: "day", Description: "every 3 days after completion"},
		},
		{
			name: "switched to after completion, keeping the schedule's day",
			rule: `{"ia":1541635200,"rc":0,"fu":8,"fa":4,"of":[{"dy":7}],"ed":64092211200,"rrv":4,"tp":1,"ts":-7,"sr":1541030400}`,
			want: &RepeatOutput{Type: "after_completion", Every: 4, Unit: "month", Description: "every 4 months after completion, starting 7 days before the deadline"},
		},
		{
			name: "every day",
			rule: `{"ia":1733961600,"rc":0,"fu":16,"fa":1,"of":[{"dy":0}],"ed":64092211200,"rrv":4,"tp":0,"ts":0,"sr":1733961600}`,
			want: &RepeatOutput{Type: "on_schedule", Every: 1, Unit: "day", Description: "every day"},
		},
		{
			name: "every 2 weeks on Monday and Thursday",
			rule: `{"ia":1795392000,"rc":0,"fu":256,"fa":2,"of":[{"wd":1},{"wd":4}],"ed":64092211200,"rrv":4,"tp":0,"ts":0,"sr":1795305600}`,
			want: &RepeatOutput{Type: "on_schedule", Every: 2, Unit: "week", Description: "every 2 weeks on Monday and Thursday"},
		},
		{
			name: "every week on three days",
			rule: `{"ia":1757289600,"rc":0,"fu":256,"fa":1,"of":[{"wd":1},{"wd":3},{"wd":5}],"ed":64092211200,"rrv":4,"tp":0,"ts":0,"sr":1757289600}`,
			want: &RepeatOutput{Type: "on_schedule", Every: 1, Unit: "week", Description: "every week on Monday, Wednesday and Friday"},
		},
		{
			name: "every month on the 18th",
			rule: `{"ia":1787011200,"rc":0,"fu":8,"fa":1,"of":[{"dy":17}],"ed":64092211200,"rrv":4,"tp":0,"ts":0,"sr":1785456000}`,
			want: &RepeatOutput{Type: "on_schedule", Every: 1, Unit: "month", Description: "every month on the 18th"},
		},
		{
			name: "every 2 months on the 1st and the last day",
			rule: `{"ia":1757289600,"rc":0,"fu":8,"fa":2,"of":[{"dy":0},{"dy":-1}],"ed":64092211200,"rrv":4,"tp":0,"ts":0,"sr":1757289600}`,
			want: &RepeatOutput{Type: "on_schedule", Every: 2, Unit: "month", Description: "every 2 months on the 1st and the last day"},
		},
		{
			name: "every month on the last Friday, 3 times",
			rule: `{"ia":1795392000,"rc":3,"fu":8,"fa":1,"of":[{"wdo":-1,"wd":5}],"rrv":4,"tp":0,"ts":-1,"sr":1795305600}`,
			want: &RepeatOutput{Type: "on_schedule", Every: 1, Unit: "month", Description: "every month on the last Friday, starting 1 day before the deadline, 3 times"},
		},
		{
			name: "every year on a date",
			rule: `{"ia":1757289600,"rc":0,"fu":4,"fa":1,"of":[{"dy":5,"mo":3}],"ed":64092211200,"rrv":4,"tp":0,"ts":0,"sr":1757289600}`,
			want: &RepeatOutput{Type: "on_schedule", Every: 1, Unit: "year", Description: "every year on April 6"},
		},
		{
			name: "every year on the second Sunday of May",
			rule: `{"ia":1757289600,"rc":0,"fu":4,"fa":1,"of":[{"wdo":2,"wd":0,"mo":4}],"ed":64092211200,"rrv":4,"tp":0,"ts":0,"sr":1757289600}`,
			want: &RepeatOutput{Type: "on_schedule", Every: 1, Unit: "year", Description: "every year on the second Sunday of May"},
		},
		{
			name: "until a date",
			rule: `{"ia":1757289600,"rc":0,"fu":256,"fa":1,"of":[{"wd":6}],"ed":1798761600,"rrv":4,"tp":0,"ts":0,"sr":1757289600}`,
			want: &RepeatOutput{Type: "on_schedule", Every: 1, Unit: "week", Description: "every week on Saturday, until 2027-01-01"},
		},
		{name: "an unknown version", rule: `{"fu":16,"fa":1,"of":[],"rrv":5,"tp":1}`},
		{name: "an unknown unit", rule: `{"fu":512,"fa":1,"of":[],"rrv":4,"tp":1}`},
		{name: "an unknown type", rule: `{"fu":16,"fa":1,"of":[],"rrv":4,"tp":2}`},
		{name: "every 0 days", rule: `{"fu":16,"fa":0,"of":[],"rrv":4,"tp":1}`},
		{name: "a weekday out of range", rule: `{"fu":256,"fa":1,"of":[{"wd":7}],"rrv":4,"tp":0}`},
		{name: "a day of the month out of range", rule: `{"fu":8,"fa":1,"of":[{"dy":31}],"rrv":4,"tp":0}`},
		{name: "a weekly schedule on a day of the month", rule: `{"fu":256,"fa":1,"of":[{"dy":3}],"rrv":4,"tp":0}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := rule(t, tt.rule)
			if got := describeRepeat(&r); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// A repeating to-do shows its repeat's rule.
func TestShowTaskShowsTheRepeat(t *testing.T) {
	fc := newFakeCloud("test@example.com",
		makeTaskItem("template", withTitle("Shave"), withRule(afterCompletion(thingscloud.FrequencyUnitDaily, 3))),
		makeTaskItem("instance", withTitle("Shave"), withTemplate("template"), withScheduledDate(day(2026, 11, 29))),
		makeTaskItem("plain", withTitle("Buy razors")),
	)
	defer fc.Close()
	tmcp := newTestThingsMCP(t, fc)

	r, err := tmcp.handleShowTask(context.Background(), makeReq(map[string]any{"uuid": "instance"}))
	if err != nil {
		t.Fatal(err)
	}
	assertNotError(t, r)
	got := resultJSON[TaskDetailOutput](t, r)
	want := &RepeatOutput{Type: "after_completion", Every: 3, Unit: "day", Description: "every 3 days after completion"}
	if !got.IsRecurring || !reflect.DeepEqual(got.Repeat, want) {
		t.Fatalf("got isRecurring %v, repeat %+v; want %+v", got.IsRecurring, got.Repeat, want)
	}

	r, err = tmcp.handleShowTask(context.Background(), makeReq(map[string]any{"uuid": "plain"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := resultJSON[TaskDetailOutput](t, r); got.IsRecurring || got.Repeat != nil {
		t.Fatalf("a plain to-do shows isRecurring %v, repeat %+v", got.IsRecurring, got.Repeat)
	}
}

// withLastDone sets the day a repeat after completion was last done (acrd).
func withLastDone(day time.Time) taskOption {
	return func(p *thingscloud.TaskActionItemPayload) {
		ts := thingscloud.Timestamp(day)
		p.ActionRequiredDate = &ts
	}
}

func editRepeat(t *testing.T, tmcp *ThingsMCP, args map[string]any) (string, bool) {
	t.Helper()
	r, err := tmcp.handleEditTask(context.Background(), makeReq(args))
	if err != nil {
		t.Fatal(err)
	}
	return resultText(t, r), r.IsError
}

func everyThreeDays() map[string]any {
	return map[string]any{"type": "after_completion", "every": float64(3), "unit": "day"}
}

// A rule change writes what the Things apps write when the rule is changed,
// as a real account's history shows: the template's modification date and its
// whole rule, with only the unit, every N and type changed, plus the next date
// (tir) when that changes. The first four cases are changes made in the apps:
// the first in 2026, the others in 2019 and 2022.
func TestChangingARepeatToAfterCompletion(t *testing.T) {
	tests := []struct {
		name     string
		rule     string
		template []taskOption
		instance []taskOption
		repeat   map[string]any
		// wantRule is the rule written; wantTemplate the template's other
		// fields, but its modification date.
		wantRule     string
		wantTemplate map[string]any
		wantRepeat   string
	}{
		{
			name:         "every 2 days to every 3 days, with its to-do open",
			rule:         `{"ia":0,"rc":0,"fu":16,"fa":2,"of":[],"ed":64092211200,"rrv":4,"tp":1,"sr":1788134400}`,
			repeat:       everyThreeDays(),
			wantRule:     `{"ia":0,"rc":0,"fu":16,"fa":3,"of":[],"ed":64092211200,"rrv":4,"tp":1,"ts":0,"sr":1788134400}`,
			wantTemplate: map[string]any{},
			wantRepeat:   "every 3 days after completion",
		},
		{
			name:         "every 5 weeks to every 6 weeks, a day before the deadline, with its to-do done",
			rule:         `{"ia":1569110400,"rc":0,"fu":256,"fa":5,"of":[{"wd":0}],"ed":64092211200,"rrv":4,"tp":1,"ts":-1,"sr":1569024000}`,
			template:     []taskOption{withDeadline(day(4001, 1, 1)), withLastDone(day(2019, 11, 7)), withTodayIndexRefDate(day(2019, 12, 11))},
			instance:     []taskOption{withStatus(thingscloud.TaskStatusCompleted)},
			repeat:       map[string]any{"type": "after_completion", "every": float64(6), "unit": "week"},
			wantRule:     `{"ia":1569110400,"rc":0,"fu":256,"fa":6,"of":[{"wd":0}],"ed":64092211200,"rrv":4,"tp":1,"ts":-1,"sr":1569024000}`,
			wantTemplate: map[string]any{"tir": float64(day(2019, 12, 18).Unix())},
			wantRepeat:   "every 6 weeks after completion, starting 1 day before the deadline",
		},
		{
			name:         "every month to every 3 months, a week before the deadline, with its to-do done",
			rule:         `{"ia":1660694400,"rc":0,"fu":8,"fa":1,"of":[{"dy":16}],"ed":64092211200,"rrv":4,"tp":1,"ts":-7,"sr":1660089600}`,
			template:     []taskOption{withDeadline(day(4001, 1, 1)), withLastDone(day(2022, 9, 17)), withTodayIndexRefDate(day(2022, 10, 10))},
			instance:     []taskOption{withStatus(thingscloud.TaskStatusCompleted)},
			repeat:       map[string]any{"type": "after_completion", "every": float64(3), "unit": "month"},
			wantRule:     `{"ia":1660694400,"rc":0,"fu":8,"fa":3,"of":[{"dy":16}],"ed":64092211200,"rrv":4,"tp":1,"ts":-7,"sr":1660089600}`,
			wantTemplate: map[string]any{"tir": float64(day(2022, 12, 10).Unix())},
			wantRepeat:   "every 3 months after completion, starting 7 days before the deadline",
		},
		{
			name:         "every 2 weeks on Sunday to after completion, with its to-do open",
			rule:         `{"ia":1551571200,"rc":0,"fu":256,"fa":2,"of":[{"wd":0}],"ed":64092211200,"rrv":4,"tp":0,"ts":-2,"sr":1551398400}`,
			template:     []taskOption{withDeadline(day(4001, 1, 1)), withTodayIndexRefDate(day(2019, 4, 12))},
			repeat:       map[string]any{"type": "after_completion", "every": float64(2), "unit": "week"},
			wantRule:     `{"ia":1551571200,"rc":0,"fu":256,"fa":2,"of":[{"wd":0}],"ed":64092211200,"rrv":4,"tp":1,"ts":-2,"sr":1551398400}`,
			wantTemplate: map[string]any{"tir": nil},
			wantRepeat:   "every 2 weeks after completion, starting 2 days before the deadline",
		},
		{
			name:         "every week on Saturday to every 3 days after completion, with its to-do open",
			rule:         `{"ia":1541808000,"rc":0,"fu":256,"fa":1,"of":[{"wd":6}],"ed":64092211200,"rrv":4,"tp":0,"ts":0,"sr":1541808000}`,
			template:     []taskOption{withTodayIndexRefDate(day(2026, 12, 5))},
			repeat:       everyThreeDays(),
			wantRule:     `{"ia":1541808000,"rc":0,"fu":16,"fa":3,"of":[],"ed":64092211200,"rrv":4,"tp":1,"ts":0,"sr":1541808000}`,
			wantTemplate: map[string]any{"tir": nil},
			wantRepeat:   "every 3 days after completion",
		},
		{
			name:         "a start before distant past, kept",
			rule:         `{"ia":1780444800,"rc":0,"fu":256,"fa":1,"of":[{"wd":3}],"ed":64092211200,"rrv":4,"tp":1,"sr":-62135769600}`,
			repeat:       map[string]any{"type": "after_completion", "every": float64(10), "unit": "day"},
			wantRule:     `{"ia":1780444800,"rc":0,"fu":16,"fa":10,"of":[],"ed":64092211200,"rrv":4,"tp":1,"ts":0,"sr":-62135769600}`,
			wantTemplate: map[string]any{},
			wantRepeat:   "every 10 days after completion",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inNewYorkAt(t, 2026, 11, 28, 11, 0)
			fc := newFakeCloud("test@example.com",
				makeTaskItem("template", append([]taskOption{withTitle("Shave"), withRule(rule(t, tt.rule))}, tt.template...)...),
				makeTaskItem("instance", append([]taskOption{withTitle("Shave"), withTemplate("template")}, tt.instance...)...),
			)
			defer fc.Close()
			tmcp := newTestThingsMCP(t, fc)

			text, isError := editRepeat(t, tmcp, map[string]any{"uuid": "instance", "repeat": tt.repeat})
			if isError {
				t.Fatalf("refused: %s", text)
			}
			if commits := fc.getCommitLog(); len(commits) != 1 {
				t.Fatalf("posted %d commits, want 1", len(commits))
			}
			written := lastCommit(t, fc)
			if got := slices.Sorted(maps.Keys(written)); !slices.Equal(got, []string{"template"}) {
				t.Fatalf("wrote %v, want only the template", written)
			}
			template := written["template"]
			if template["md"] == nil {
				t.Fatalf("template %v has no modification date", template)
			}
			var wantRule map[string]any
			if err := json.Unmarshal([]byte(tt.wantRule), &wantRule); err != nil {
				t.Fatal(err)
			}
			if got := template["rr"]; !reflect.DeepEqual(got, wantRule) {
				t.Fatalf("rule got %v\nwant %v", got, wantRule)
			}
			delete(template, "md")
			delete(template, "rr")
			if !reflect.DeepEqual(template, tt.wantTemplate) {
				t.Fatalf("template got %v, want %v", template, tt.wantTemplate)
			}
			var result map[string]string
			if err := json.Unmarshal([]byte(text), &result); err != nil {
				t.Fatalf("decode result %s: %v", text, err)
			}
			if result["repeat"] != tt.wantRepeat {
				t.Fatalf("result says repeat %q, want %q", result["repeat"], tt.wantRepeat)
			}
			if got := describeRepeat(tmcp.getState().Tasks["template"].Repeater); got == nil || got.Description != tt.wantRepeat {
				t.Fatalf("local state's rule is %+v, want %q", got, tt.wantRepeat)
			}
		})
	}
}

// The next one comes from the new rule once the open to-do is done.
func TestCompletingAfterARuleChange(t *testing.T) {
	inNewYorkAt(t, 2026, 11, 28, 11, 0)
	fc := newFakeCloud("test@example.com",
		makeTaskItem("template", withTitle("Shave"), withRule(rule(t, `{"ia":0,"rc":0,"fu":16,"fa":2,"of":[],"ed":64092211200,"rrv":4,"tp":1,"sr":1788134400}`))),
		makeTaskItem("instance", withTitle("Shave"), withTemplate("template")),
	)
	defer fc.Close()
	tmcp := newTestThingsMCP(t, fc)

	if text, isError := editRepeat(t, tmcp, map[string]any{"uuid": "instance", "repeat": everyThreeDays()}); isError {
		t.Fatalf("rule change refused: %s", text)
	}
	if text, isError := editRepeat(t, tmcp, map[string]any{"uuid": "instance", "status": "completed"}); isError {
		t.Fatalf("completion refused: %s", text)
	}
	want := map[string]any{"acrd": float64(day(2026, 11, 28).Unix()), "tir": float64(day(2026, 12, 1).Unix())}
	if got := lastCommit(t, fc)["template"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("template got %v, want %v", got, want)
	}
}

// A rule change with other edits writes the to-do and its repeat in one
// commit.
func TestARuleChangeWithOtherEdits(t *testing.T) {
	fc := newFakeCloud("test@example.com",
		makeTaskItem("template", withTitle("Shave"), withRule(rule(t, `{"ia":0,"rc":0,"fu":16,"fa":2,"of":[],"ed":64092211200,"rrv":4,"tp":1,"sr":1788134400}`))),
		makeTaskItem("instance", withTitle("Shave"), withTemplate("template")),
	)
	defer fc.Close()
	tmcp := newTestThingsMCP(t, fc)

	if text, isError := editRepeat(t, tmcp, map[string]any{"uuid": "instance", "title": "Shave and trim", "repeat": everyThreeDays()}); isError {
		t.Fatalf("refused: %s", text)
	}
	written := lastCommit(t, fc)
	if written["instance"]["tt"] != "Shave and trim" || written["template"]["rr"] == nil {
		t.Fatalf("wrote %v, want the title on the to-do and the rule on its repeat", written)
	}
}

func TestRuleChangesThisCantMake(t *testing.T) {
	count := `{"ia":0,"rc":5,"fu":16,"fa":2,"of":[],"rrv":4,"tp":1,"sr":1788134400}`
	ends := `{"ia":0,"rc":0,"fu":16,"fa":2,"of":[],"ed":1798761600,"rrv":4,"tp":1,"sr":1788134400}`
	every2 := `{"ia":0,"rc":0,"fu":16,"fa":2,"of":[],"ed":64092211200,"rrv":4,"tp":1,"sr":1788134400}`
	weekly := `{"ia":1795392000,"rc":0,"fu":256,"fa":1,"of":[{"wd":1}],"ed":64092211200,"rrv":4,"tp":0,"ts":0,"sr":1795305600}`
	tests := []struct {
		name     string
		rule     string
		template []taskOption
		instance []taskOption
		args     map[string]any
		want     string
	}{
		{name: "a repeat on a schedule", rule: every2, args: map[string]any{"repeat": map[string]any{"type": "on_schedule", "unit": "week"}}, want: "set in the Things app"},
		{name: "weekdays", rule: every2, args: map[string]any{"repeat": map[string]any{"type": "after_completion", "unit": "week", "weekdays": []any{"monday"}}}, want: "set in the Things app"},
		{name: "no type", rule: every2, args: map[string]any{"repeat": map[string]any{"every": float64(3), "unit": "day"}}, want: `type must be "after_completion"`},
		{name: "no unit", rule: every2, args: map[string]any{"repeat": map[string]any{"type": "after_completion", "every": float64(3)}}, want: "unit must be"},
		{name: "every 0 days", rule: every2, args: map[string]any{"repeat": map[string]any{"type": "after_completion", "every": float64(0), "unit": "day"}}, want: "whole number from 1"},
		{name: "every 1.5 days", rule: every2, args: map[string]any{"repeat": map[string]any{"type": "after_completion", "every": 1.5, "unit": "day"}}, want: "whole number from 1"},
		{name: "an unknown field", rule: every2, args: map[string]any{"repeat": map[string]any{"type": "after_completion", "unit": "day", "starts": "2026-12-01"}}, want: `no "starts"`},
		{name: "not an object", rule: every2, args: map[string]any{"repeat": "every 3 days"}, want: "must be an object"},
		{name: "with a status change", rule: every2, args: map[string]any{"repeat": everyThreeDays(), "status": "completed"}, want: "separate calls"},
		{name: "a set count", rule: count, want: "ends after a count or on a date"},
		{name: "an end date", rule: ends, want: "ends after a count or on a date"},
		{name: "a start before the deadline as long as the new interval", rule: `{"ia":1660694400,"rc":0,"fu":8,"fa":1,"of":[{"dy":16}],"ed":64092211200,"rrv":4,"tp":1,"ts":-7,"sr":1660089600}`, template: []taskOption{withDeadline(day(4001, 1, 1))}, args: map[string]any{"repeat": map[string]any{"type": "after_completion", "every": float64(7), "unit": "day"}}, want: "starts each to-do 7 days before its deadline, too early for one every 7 days after completion"},
		{name: "neither a count nor an end date", rule: `{"ia":0,"rc":0,"fu":16,"fa":2,"of":[],"rrv":4,"tp":1,"sr":1788134400}`, want: "can't be read here"},
		{name: "a schedule with none of its to-dos open", rule: weekly, instance: []taskOption{withStatus(thingscloud.TaskStatusCompleted)}, want: "none of its to-dos is open"},
		{name: "repeat in the Trash", rule: every2, template: []taskOption{withTrashed()}, want: "can't be read here"},
		{name: "repeat finished", rule: every2, template: []taskOption{withStatus(thingscloud.TaskStatusCompleted)}, want: "can't be read here"},
		{name: "done with no last completion", rule: every2, instance: []taskOption{withStatus(thingscloud.TaskStatusCompleted)}, want: "can't be read here"},
		{name: "an unknown rule version", rule: `{"ia":0,"rc":0,"fu":16,"fa":2,"of":[],"ed":64092211200,"rrv":5,"tp":1,"sr":1788134400}`, want: "can't be read here"},
		{name: "a repeating project", rule: every2, instance: []taskOption{withTaskType(thingscloud.TaskTypeProject)}, want: "repeating project"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := newFakeCloud("test@example.com",
				makeTaskItem("template", append([]taskOption{withTitle("Shave"), withRule(rule(t, tt.rule))}, tt.template...)...),
				makeTaskItem("instance", append([]taskOption{withTitle("Shave"), withTemplate("template")}, tt.instance...)...),
			)
			defer fc.Close()
			tmcp := newTestThingsMCP(t, fc)

			args := map[string]any{"uuid": "instance", "repeat": everyThreeDays()}
			for k, v := range tt.args {
				args[k] = v
			}
			assertRefused(t, fc, func() (string, bool) { return editRepeat(t, tmcp, args) }, tt.want)
		})
	}

	t.Run("a to-do that doesn't repeat", func(t *testing.T) {
		fc := newFakeCloud("test@example.com", makeTaskItem("plain", withTitle("Buy razors")))
		defer fc.Close()
		tmcp := newTestThingsMCP(t, fc)
		assertRefused(t, fc, func() (string, bool) {
			return editRepeat(t, tmcp, map[string]any{"uuid": "plain", "repeat": everyThreeDays()})
		}, "doesn't repeat")
	})
	t.Run("a template with a newer repeat rule", func(t *testing.T) {
		fc := newFakeCloud("test@example.com",
			withNewerRepeatRule(t, makeTaskItem("template", withTitle("Shave"), withRule(rule(t, every2)))),
			makeTaskItem("instance", withTitle("Shave"), withTemplate("template")),
		)
		defer fc.Close()
		tmcp := newTestThingsMCP(t, fc)
		assertRefused(t, fc, func() (string, bool) {
			return editRepeat(t, tmcp, map[string]any{"uuid": "instance", "repeat": everyThreeDays()})
		}, "can't be read here")
	})
}

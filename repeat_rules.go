package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	thingscloud "github.com/arthursoares/things-cloud-sdk"
)

// A repeating to-do's rule lives on its repeat's hidden template, as rr
// (version rrv 4):
//
//   - tp: 0 repeats on a schedule, 1 after completion.
//   - fu: the unit (16 day, 256 week, 8 month, 4 year); fa: every how many.
//   - of: on which days, for a repeat on a schedule: [{wd}] weekdays (0 is
//     Sunday), [{dy}] days of the month (0 is the 1st, -1 the last),
//     [{wdo, wd}] the nth weekday of the month (-1 the last), [{dy, mo}] a day
//     of the year (mo 0 is January), and [{dy: 0}] for every N days. A repeat
//     after completion ignores it: one made that way has [], and one switched
//     from a schedule keeps the schedule's.
//   - ia: the first occurrence, which a schedule counts from; 0 for a rule
//     made as after completion. sr: the day the schedule starts from.
//   - ed: the last day (4001-01-01 for never), or rc: how many times (0 for no
//     count). ts: how many days before its deadline each to-do starts (zero or
//     negative).
//
// The apps write every field of the rule each time they change it.

// RepeatOutput is a repeating to-do's rule, as the Things apps show it.
type RepeatOutput struct {
	// Type is after_completion or on_schedule.
	Type  string `json:"type"`
	Every int    `json:"every"`
	// Unit is day, week, month or year.
	Unit string `json:"unit"`
	// Description says the whole rule in words, such as "every 3 days after
	// completion" or "every 2 weeks on Monday and Thursday".
	Description string `json:"description"`
}

var unitNames = map[thingscloud.FrequencyUnit]string{
	thingscloud.FrequencyUnitDaily:   "day",
	thingscloud.FrequencyUnitWeekly:  "week",
	thingscloud.FrequencyUnitMonthly: "month",
	thingscloud.FrequencyUnitYearly:  "year",
}

var weekdayNames = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

// neverEnds is the end date (ed) of a repeat that never ends.
var neverEnds = time.Date(4001, time.January, 1, 0, 0, 0, 0, time.UTC)

// repeatOf returns the rule of task's repeat, or nil when task doesn't repeat
// or its template can't be read.
func (t *ThingsMCP) repeatOf(task *thingscloud.Task) *thingscloud.RepeaterConfiguration {
	if len(task.RecurrenceIDs) == 0 {
		return nil
	}
	template := t.getState().Tasks[task.RecurrenceIDs[0]]
	if template == nil || template.ModernRepeater {
		return nil
	}
	return template.Repeater
}

// describeRepeat returns a rule as RepeatOutput, or nil for a rule this
// server can't read.
func describeRepeat(rule *thingscloud.RepeaterConfiguration) *RepeatOutput {
	if rule == nil || rule.Version != 4 || rule.FrequencyAmplitude < 1 {
		return nil
	}
	unit, ok := unitNames[rule.FrequencyUnit]
	if !ok {
		return nil
	}
	out := &RepeatOutput{Every: int(rule.FrequencyAmplitude), Unit: unit}
	description := "every " + unit
	if out.Every > 1 {
		description = fmt.Sprintf("every %d %ss", out.Every, unit)
	}
	switch rule.Type {
	case repeatAfterCompletion:
		out.Type = "after_completion"
		description += " after completion"
	case repeatOnSchedule:
		out.Type = "on_schedule"
		on, ok := describeDays(rule)
		if !ok {
			return nil
		}
		if on != "" {
			description += " on " + on
		}
	default:
		return nil
	}
	if rule.TimeShift < 0 {
		description += fmt.Sprintf(", starting %s before the deadline", plural(-rule.TimeShift, "day"))
	}
	if rule.RepeatCount != nil && *rule.RepeatCount > 0 {
		description += ", " + plural(int(*rule.RepeatCount), "time")
	} else if rule.LastScheduledAt != nil && rule.LastScheduledAt.Time().Before(neverEnds) {
		description += ", until " + rule.LastScheduledAt.Time().Format("2006-01-02")
	}
	out.Description = description
	return out
}

// describeDays says on which days a repeat on a schedule comes. It reports
// false for days it can't read.
func describeDays(rule *thingscloud.RepeaterConfiguration) (string, bool) {
	var days []string
	for _, of := range rule.DetailConfiguration {
		switch {
		case rule.FrequencyUnit == thingscloud.FrequencyUnitDaily:
			// Every N days carries [{dy: 0}], which names no day.
		case of.Weekday != nil && (*of.Weekday < time.Sunday || *of.Weekday > time.Saturday):
			return "", false
		case rule.FrequencyUnit == thingscloud.FrequencyUnitWeekly && of.Weekday != nil && of.MonthOf == nil:
			days = append(days, weekdayNames[*of.Weekday])
		case rule.FrequencyUnit == thingscloud.FrequencyUnitMonthly && of.Day != nil && of.Weekday == nil:
			if *of.Day < -1 || *of.Day > 30 {
				return "", false
			}
			days = append(days, "the "+dayOfMonthName(*of.Day))
		case rule.FrequencyUnit == thingscloud.FrequencyUnitMonthly && of.Weekday != nil && of.MonthOf != nil:
			nth, ok := nthName(*of.MonthOf)
			if !ok {
				return "", false
			}
			days = append(days, "the "+nth+" "+weekdayNames[*of.Weekday])
		case rule.FrequencyUnit == thingscloud.FrequencyUnitYearly && of.Month != nil && *of.Month >= 0 && *of.Month < 12:
			month := time.Month(*of.Month + 1).String()
			switch {
			case of.Day != nil && of.Weekday == nil && *of.Day == -1:
				days = append(days, "the last day of "+month)
			case of.Day != nil && of.Weekday == nil && *of.Day >= 0 && *of.Day <= 30:
				days = append(days, fmt.Sprintf("%s %d", month, *of.Day+1))
			case of.Weekday != nil && of.MonthOf != nil:
				nth, ok := nthName(*of.MonthOf)
				if !ok {
					return "", false
				}
				days = append(days, "the "+nth+" "+weekdayNames[*of.Weekday]+" of "+month)
			default:
				return "", false
			}
		default:
			return "", false
		}
	}
	return joinWords(days), true
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// dayOfMonthName names a day of the month as of has it, counting from 0:
// "1st" for 0, "22nd" for 21, and "last day" for -1.
func dayOfMonthName(dy int64) string {
	if dy == -1 {
		return "last day"
	}
	n := dy + 1
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return fmt.Sprintf("%d%s", n, suffix)
}

// nthName names the nth weekday of a month (wdo): 1 to 5, or -1 for the last.
func nthName(n int64) (string, bool) {
	switch n {
	case 1:
		return "first", true
	case 2:
		return "second", true
	case 3:
		return "third", true
	case 4:
		return "fourth", true
	case 5:
		return "fifth", true
	case -1:
		return "last", true
	}
	return "", false
}

// joinWords joins a list as "a", "a and b" or "a, b and c".
func joinWords(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// repeatArg is a rule asked for with things_edit_item's repeat argument: every
// N units after completion.
type repeatArg struct {
	every int64
	unit  thingscloud.FrequencyUnit
}

// maxRepeatEvery bounds a rule's every N.
const maxRepeatEvery = 999

var (
	errRepeatArg      = errors.New(`repeat must be an object such as {"type": "after_completion", "every": 3, "unit": "day"}`)
	errRepeatSchedule = errors.New("a repeat on a schedule is set in the Things app; repeat here takes type after_completion")
)

// parseRepeatArg reads things_edit_item's repeat argument.
func parseRepeatArg(v any) (*repeatArg, error) {
	m, ok := v.(map[string]any)
	if s, isString := v.(string); isString {
		ok = json.Unmarshal([]byte(s), &m) == nil
	}
	if !ok || m == nil {
		return nil, errRepeatArg
	}
	for key := range m {
		switch key {
		case "type", "every", "unit":
		case "weekdays", "days_of_month":
			return nil, errRepeatSchedule
		default:
			return nil, fmt.Errorf("repeat has no %q: it takes type, every and unit", key)
		}
	}
	switch m["type"] {
	case "after_completion":
	case "on_schedule":
		return nil, errRepeatSchedule
	default:
		return nil, errors.New(`repeat's type must be "after_completion"`)
	}
	arg := &repeatArg{every: 1}
	if v, ok := m["every"]; ok {
		n, isNumber := v.(float64)
		if !isNumber || n != float64(int64(n)) || n < 1 || n > maxRepeatEvery {
			return nil, fmt.Errorf("repeat's every must be a whole number from 1 to %d", maxRepeatEvery)
		}
		arg.every = int64(n)
	}
	unit, _ := m["unit"].(string)
	switch unit {
	case "day":
		arg.unit = thingscloud.FrequencyUnitDaily
	case "week":
		arg.unit = thingscloud.FrequencyUnitWeekly
	case "month":
		arg.unit = thingscloud.FrequencyUnitMonthly
	case "year":
		arg.unit = thingscloud.FrequencyUnitYearly
	default:
		return nil, errors.New(`repeat's unit must be "day", "week", "month" or "year"`)
	}
	return arg, nil
}

var (
	errNotRepeating   = errors.New("this to-do doesn't repeat; set up a repeat in the Things app")
	errRuleUnreadable = errors.New("this to-do's repeat can't be read here, so its rule can't be changed here; change it in the Things app")
	errRuleEnds       = errors.New("this to-do's repeat ends after a count or on a date; change it in the Things app, which keeps that")
	errRuleProject    = errors.New("this is a repeating project; change its repeat in the Things app")
	errRuleNoOpenToDo = errors.New("this to-do repeats on a schedule and none of its to-dos is open, so when the next one would come after completion isn't known here; change it in the Things app, or here once its next to-do is out")
)

// ruleChange returns what giving instance's repeat the rule arg asks for
// writes, and the new rule. It writes what the Things apps write when a rule
// is changed to one after completion, as a real account's history shows: the
// template's modification date and its whole rule, with the unit and every N
// changed and the rest kept, and:
//
//   - while one of its to-dos is open, nothing else for a rule after
//     completion, whose next to-do comes once that one is done; a rule that
//     was on a schedule also gives up its next date (tir);
//   - once its to-do is done, the next date its last completion (acrd) gives
//     under the new rule, for a rule that was already after completion. One
//     on a schedule has no last completion, so that's refused.
//
// A rule whose unit changes gets the days of a rule made as after completion
// ([]), not the old unit's. Changes to a schedule, rules with a count or an
// end, a start before the deadline that isn't shorter than the new interval,
// and repeats it can't read are refused.
func (t *ThingsMCP) ruleChange(instance *thingscloud.Task, arg *repeatArg) (*writeEnvelope, *RepeatOutput, error) {
	if len(instance.RecurrenceIDs) == 0 {
		return nil, nil, errNotRepeating
	}
	if instance.Type != thingscloud.TaskTypeTask {
		return nil, nil, errRuleProject
	}
	state := t.getState()
	template := state.Tasks[instance.RecurrenceIDs[0]]
	if template == nil || template.ModernRepeater || template.Repeater == nil || template.InTrash || template.Status != thingscloud.TaskStatusPending {
		return nil, nil, errRuleUnreadable
	}
	old := template.Repeater
	if describeRepeat(old) == nil {
		return nil, nil, errRuleUnreadable
	}
	switch {
	case old.RepeatCount != nil && *old.RepeatCount > 0:
		return nil, nil, errRuleEnds
	case old.LastScheduledAt == nil:
		// The apps write an end date with every rule that has no count.
		return nil, nil, errRuleUnreadable
	case old.LastScheduledAt.Time().Before(neverEnds):
		return nil, nil, errRuleEnds
	}
	if old.TimeShift > 0 || (old.TimeShift != 0 && template.DeadlineDate == nil) {
		return nil, nil, errRuleUnreadable
	}
	open := false
	for _, task := range state.Tasks {
		if containsStr(task.RecurrenceIDs, template.UUID) && task.Status == thingscloud.TaskStatusPending && !task.InTrash {
			open = true
			break
		}
	}

	rule := *old
	rule.Type = repeatAfterCompletion
	rule.FrequencyAmplitude = arg.every
	if arg.unit != old.FrequencyUnit {
		rule.FrequencyUnit = arg.unit
		rule.DetailConfiguration = []thingscloud.RepeaterDetailConfiguration{}
	}
	if early := int64(-rule.TimeShift); early > 0 && early >= shortestDays(&rule) {
		return nil, nil, fmt.Errorf("this to-do's repeat starts each to-do %s before its deadline, too early for one %s; change it in the Things app, which sets both", plural(int(early), "day"), describeRepeat(&rule).Description)
	}
	payload := map[string]any{"md": nowTs(), "rr": wireRule(&rule)}
	switch {
	case open && old.Type == repeatOnSchedule:
		payload["tir"] = nil
	case open:
	case old.Type == repeatOnSchedule:
		return nil, nil, errRuleNoOpenToDo
	case template.AfterCompletionReferenceDate == nil:
		return nil, nil, errRuleUnreadable
	default:
		next, err := nextAfterCompletion(&rule, template.DeadlineDate != nil, *template.AfterCompletionReferenceDate)
		if err != nil {
			return nil, nil, err
		}
		payload["tir"] = next.Unix()
	}
	return &writeEnvelope{id: template.UUID, action: 1, kind: "Task6", payload: payload}, describeRepeat(&rule), nil
}

// shortestDays is the fewest days one of a rule's intervals takes.
func shortestDays(r *thingscloud.RepeaterConfiguration) int64 {
	days := map[thingscloud.FrequencyUnit]int64{
		thingscloud.FrequencyUnitDaily:   1,
		thingscloud.FrequencyUnitWeekly:  7,
		thingscloud.FrequencyUnitMonthly: 28,
		thingscloud.FrequencyUnitYearly:  365,
	}[r.FrequencyUnit]
	return days * r.FrequencyAmplitude
}

// wireRule is a rule as the Things apps write it: every field, its dates in
// seconds, 0 for a first occurrence or start it hasn't got, and no end date
// when it has a count.
func wireRule(r *thingscloud.RepeaterConfiguration) map[string]any {
	of := r.DetailConfiguration
	if of == nil {
		of = []thingscloud.RepeaterDetailConfiguration{}
	}
	var count int64
	if r.RepeatCount != nil {
		count = *r.RepeatCount
	}
	rule := map[string]any{
		"rrv": r.Version, "tp": r.Type, "fu": int64(r.FrequencyUnit), "fa": r.FrequencyAmplitude, "of": of,
		"ia": timestampOrZero(r.FirstScheduledAt), "sr": timestampOrZero(r.StartReference),
		"rc": count, "ts": r.TimeShift,
	}
	if count == 0 {
		rule["ed"] = timestampOrZero(r.LastScheduledAt)
	}
	return rule
}

// timestampOrZero is a rule's date as Things Cloud writes it: seconds, or 0
// for none.
func timestampOrZero(ts *thingscloud.Timestamp) float64 {
	if ts == nil {
		return 0
	}
	tt := time.Time(*ts)
	return float64(tt.Unix()) + float64(tt.Nanosecond())/1e9
}

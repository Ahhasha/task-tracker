package task

import (
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

func ComputeOccurrences(rule *taskdomain.RecurrenceRule, from, to time.Time) []time.Time {
	if rule == nil {
		return nil
	}
	var dates []time.Time
	start := rule.StartDate
	if from.After(start) {
		start = from
	}
	end := to
	if rule.EndDate != nil && rule.EndDate.Before(to) {
		end = *rule.EndDate
	}

	switch rule.RuleType {
	case taskdomain.RuleTypeEveryNDays:
		interval, ok := rule.Params["interval_days"].(float64)
		if !ok {
			return nil
		}
		days := int(interval)
		if days <= 0 {
			return nil
		}
		cur := start
		for cur.Before(end) || cur.Equal(end) {
			dates = append(dates, cur)
			cur = cur.AddDate(0, 0, days)
		}
	case taskdomain.RuleTypeMonthlyDay:
		day, ok := rule.Params["day_of_month"].(float64)
		if !ok {
			return nil
		}
		dayInt := int(day)
		if dayInt < 1 || dayInt > 30 {
			return nil
		}
		year := start.Year()
		month := start.Month()
		for {
			t := time.Date(year, month, dayInt, 0, 0, 0, 0, time.UTC)
			if t.Month() != month {
				month++
				if month > 12 {
					month = 1
					year++
				}
				continue
			}
			if t.After(end) {
				break
			}
			if t.After(start) || t.Equal(start) {
				dates = append(dates, t)
			}
			month++
			if month > 12 {
				month = 1
				year++
			}
		}
	case taskdomain.RuleTypeSpecificDates:
		datesRaw, ok := rule.Params["dates"].([]interface{})
		if !ok {
			return nil
		}
		for _, d := range datesRaw {
			if ds, ok := d.(string); ok {
				t, err := time.Parse(time.RFC3339, ds)
				if err == nil && (t.After(start) || t.Equal(start)) && (t.Before(end) || t.Equal(end)) {
					dates = append(dates, t)
				}
			}
		}
	case taskdomain.RuleTypeOddEven:
		parity, ok := rule.Params["parity"].(string)
		if !ok || (parity != "even" && parity != "odd") {
			return nil
		}
		cur := start
		for cur.Before(end) || cur.Equal(end) {
			day := cur.Day()
			if (parity == "even" && day%2 == 0) || (parity == "odd" && day%2 == 1) {
				dates = append(dates, cur)
			}
			cur = cur.AddDate(0, 0, 1)
		}
	}
	return dates
}

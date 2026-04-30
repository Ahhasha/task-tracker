package task

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

const (
	RuleTypeEveryNDays    = "every_n_days"
	RuleTypeMonthlyDay    = "monthly_day"
	RuleTypeSpecificDates = "specific_dates"
	RuleTypeOddEven       = "odd_even"
)

type JSONB map[string]interface{}

func (j JSONB) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

func (j *JSONB) Scan(src interface{}) error {
	if src == nil {
		*j = nil
		return nil
	}
	var data []byte
	switch v := src.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return errors.New("failed to scan JSONB: expected []byte or string")
	}
	return json.Unmarshal(data, j)
}

type RecurrenceRule struct {
	ID        int64      `json:"id" db:"id"`
	TaskID    int64      `json:"task_id" db:"task_id"`
	RuleType  string     `json:"rule_type" db:"rule_type"`
	Params    JSONB      `json:"params" db:"params"`
	StartDate time.Time  `json:"start_date" db:"start_date"`
	EndDate   *time.Time `json:"end_date,omitempty" db:"end_date"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
}

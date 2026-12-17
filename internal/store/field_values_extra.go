package store

import (
	"context"
	"encoding/json"
	"fmt"
)

// SetIssueFieldValueTyped writes a value for a custom field on an issue.
func (s *Store) SetIssueFieldValueTyped(ctx context.Context, issueID, fieldID int, in map[string]any) error {
	var projectID, issueProjectID int
	if err := s.Pool.QueryRow(ctx, `SELECT project_id FROM custom_field WHERE id=$1`, fieldID).Scan(&projectID); err != nil {
		return ErrNotFound
	}
	if err := s.Pool.QueryRow(ctx, `SELECT project_id FROM issue WHERE id=$1`, issueID).Scan(&issueProjectID); err != nil {
		return ErrNotFound
	}
	if projectID != issueProjectID {
		return fmt.Errorf("field does not belong to issue project")
	}
	getS := func(k string) any {
		if v, ok := in[k].(string); ok {
			return v
		}
		return nil
	}
	val := in["value"]
	if _, has := in["value"]; !has {
		// Legacy shape: typed keys.
		if v := getS("text"); v != nil {
			val = v
		} else if v, ok := in["number"].(float64); ok {
			val = v
		} else if v, ok := in["bool"].(bool); ok {
			val = v
		} else if v := getS("date"); v != nil {
			val = v
		} else if v := getS("datetime"); v != nil {
			val = v
		} else if v := getS("userId"); v != nil {
			val = v
		}
	}
	var text, dateVal, dtVal, dtEnd, userID any
	var num any
	var b any
	var optionIDs, userIDs any = "[]", "[]"
	if val != nil {
		switch v := val.(type) {
		case string:
			text = v
		case float64:
			num = v
		case int:
			num = float64(v)
		case bool:
			b = v
		default:
			text = fmt.Sprint(v)
		}
	}
	if v, ok := in["valueEnd"].(string); ok && v != "" {
		dtEnd = v
	}
	if arr, ok := in["optionIds"].([]any); ok {
		bytes, _ := json.Marshal(intSliceFromAny(arr))
		optionIDs = string(bytes)
	} else if arr, ok := in["optionIds"].([]int); ok {
		bytes, _ := json.Marshal(arr)
		optionIDs = string(bytes)
	}
	if arr, ok := in["userIds"].([]any); ok {
		bytes, _ := json.Marshal(stringSliceFromAny(arr))
		userIDs = string(bytes)
	} else if arr, ok := in["userIds"].([]string); ok {
		bytes, _ := json.Marshal(arr)
		userIDs = string(bytes)
	}
	if userID == nil {
		if v, ok := in["userId"].(string); ok && v != "" {
			userID = v
		}
	}
	// Clear everything when the value was explicitly set to null.
	if v, has := in["value"]; has && v == nil {
		optionIDs, userIDs = "[]", "[]"
		text, num, b, dateVal, dtVal, dtEnd, userID = nil, nil, nil, nil, nil, nil, nil
	}
	// Map string values into date/datetime columns based on field type.
	var fieldType string
	_ = s.Pool.QueryRow(ctx, `SELECT field_type FROM custom_field WHERE id=$1`, fieldID).Scan(&fieldType)
	if text != nil {
		if ts, ok := text.(string); ok {
			switch fieldType {
			case "date":
				dateVal, text = ts, nil
			case "datetime", "datetime_range":
				dtVal, text = ts, nil
			case "member":
				userID, text = ts, nil
			}
		}
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO issue_field_value(issue_id,field_id,value_text,value_number,value_bool,value_date,value_datetime,value_datetime_end,value_user_id,option_ids,user_ids)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (issue_id,field_id) DO UPDATE SET value_text=EXCLUDED.value_text,value_number=EXCLUDED.value_number,
		value_bool=EXCLUDED.value_bool,value_date=EXCLUDED.value_date,value_datetime=EXCLUDED.value_datetime,
		value_datetime_end=EXCLUDED.value_datetime_end,value_user_id=EXCLUDED.value_user_id,
		option_ids=EXCLUDED.option_ids,user_ids=EXCLUDED.user_ids`,
		issueID, fieldID, text, num, b, dateVal, dtVal, dtEnd, userID, optionIDs, userIDs)
	return err
}

func intSliceFromAny(in []any) []int {
	out := []int{}
	for _, v := range in {
		if f, ok := v.(float64); ok {
			out = append(out, int(f))
		}
	}
	return out
}

func stringSliceFromAny(in []any) []string {
	out := []string{}
	for _, v := range in {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

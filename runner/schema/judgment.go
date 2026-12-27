package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// UnmarshalJSON 让人工复核和 Judge 共用严格解码，避免将 null 评分解释为有效的零分。
func (j *Judgment) UnmarshalJSON(data []byte) error {
	type plain Judgment
	var wire struct {
		plain
		Scores map[string]*int `json:"scores"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&wire); err != nil {
		return err
	}
	if wire.Scores != nil {
		wire.plain.Scores = make(map[string]int, len(wire.Scores))
		for name, score := range wire.Scores {
			if score == nil {
				return fmt.Errorf("scores.%s must be an integer, got null", name)
			}
			wire.plain.Scores[name] = *score
		}
	}
	*j = Judgment(wire.plain)
	return nil
}

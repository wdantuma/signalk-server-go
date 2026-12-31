package sentence

import (
	"log"
	"math"
	"reflect"
	"time"

	"github.com/adrianmo/go-nmea"
	"github.com/wdantuma/signalk-server-go/converter/base"
	"github.com/wdantuma/signalk-server-go/ref"
	"github.com/wdantuma/signalk-server-go/signalk"
	"github.com/wdantuma/signalk-server-go/signalkserver/state"
)

type SentenceBase struct {
	Sentence string
	Fields   []base.Field
	State    state.ServerState
	// Decode is optional. It can add fields that go-nmea does not provide and
	// returns false when there is nothing to convert, for example for a void
	// sentence or an incomplete multi sentence message.
	Decode func(sentence nmea.Sentence, source string, fields base.InputFields) bool
}

func NewSentenceBase(sentence string) *SentenceBase {
	return &SentenceBase{Sentence: sentence, Fields: make([]base.Field, 0)}

}

func (baseSentence *SentenceBase) getDelta(sentence nmea.Sentence, source string) signalk.DeltaJson {
	delta := signalk.DeltaJson{}
	delta.Context = ref.String(baseSentence.State.GetSelf())
	update := signalk.DeltaJsonUpdatesElem{}
	update.Timestamp = ref.UTCTimeStamp(time.Now()) // TODO get from source
	update.Source = &signalk.Source{
		Sentence: &baseSentence.Sentence,
		Type:     "NMEA0183",
		Label:    source,
	}

	//update.Values = pgnConverter.Convert(update.Values)
	delta.Updates = append(delta.Updates, update)
	return delta
}

func (baseSentence *SentenceBase) Convert(sentence nmea.Sentence, source string) (signalk.DeltaJson, bool) {
	delta := baseSentence.getDelta(sentence, source)
	fields := make(base.InputFields)
	metadata := make(map[string]signalk.Meta)

	r := reflect.ValueOf(sentence)
	for i := 0; i < r.NumField(); i++ {
		value := r.Field(i).Interface()
		if isAvailable(value) {
			fields[r.Type().Field(i).Name] = value
		}
	}
	if baseSentence.Decode != nil && !baseSentence.Decode(sentence, source, fields) {
		return delta, false
	}
	var include bool = false
	for _, field := range baseSentence.Fields {

		val := signalk.DeltaJsonUpdatesElemValuesElem{}
		meta := signalk.DeltaJsonUpdatesElemMetaElem{}
		if field.Context != nil {
			delta.Context = field.Context(fields)
		} else {
			val.Path = field.Node
			if field.NodeFunc != nil {
				val.Path = field.NodeFunc(fields)
			}
			meta.Path = val.Path
			if field.Source != "" {
				value, ok := fields[field.Source]
				if !ok {
					continue
				}
				m, ok := metadata[field.Source]
				if ok {
					meta.Value = m
				}
				val.Value = value
			} else if field.Value != nil {
				val.Value = field.Value(fields)
			} else {
				log.Println("No value function")
				continue
			}
			if (field.Filter != nil && field.Filter(fields)) || field.Filter == nil {
				include = true
				delta.Updates[len(delta.Updates)-1].Meta = append(delta.Updates[len(delta.Updates)-1].Meta, meta)
				delta.Updates[len(delta.Updates)-1].Values = append(delta.Updates[len(delta.Updates)-1].Values, val)
			}
		}
	}

	return delta, include
}

func (baseSentence *SentenceBase) Init(state state.ServerState) bool {
	baseSentence.State = state
	return true
}

// isAvailable returns false for the values an empty field is parsed to, see
// source/nmea0183/parser.go
func isAvailable(value interface{}) bool {
	switch v := value.(type) {
	case float64:
		return !math.IsNaN(v)
	case int64:
		return v != math.MaxInt64
	case string:
		return v != ""
	case []string:
		return len(v) > 0
	case nmea.Time:
		return v.Valid
	case nmea.Date:
		return v.Valid
	default:
		return true
	}
}

func Float64Value(value interface{}) float64 {
	switch v := value.(type) {
	case float64:
		return v
	default:
		return 0
	}
}

func Int64Value(value interface{}) int64 {
	switch v := value.(type) {
	case int64:
		return v
	default:
		return 0
	}
}

func StringValue(value interface{}) string {
	switch v := value.(type) {
	case string:
		return v
	default:
		return ""
	}
}

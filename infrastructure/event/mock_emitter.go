package event

type MockEmitter struct {
	Events []EmittedEvent
}

type EmittedEvent struct {
	Name string
	Data interface{}
}

func NewMockEmitter() *MockEmitter {
	return &MockEmitter{}
}

func (e *MockEmitter) Emit(eventName string, data interface{}) {
	e.Events = append(e.Events, EmittedEvent{Name: eventName, Data: data})
}

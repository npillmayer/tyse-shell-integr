package stream

import "encoding/json"

type plainJSON struct{}

func (plainJSON) encode(m message) ([]byte, error) {
	var o object
	if m.ask {
		q, err := encodeQuestion(m.req)
		if err != nil {
			return nil, err
		}
		o = object{"type": "ask", "question": q}
	} else if result, fault := encodeResult(m); fault != nil {
		o = object{"type": "error", "error": object{"code": fault.code, "message": fault.message}}
	} else {
		o = result
		o["type"] = "reply"
	}
	o["id"] = m.id
	return json.Marshal(o)
}

func (plainJSON) decode(data []byte) (message, error) {
	o, err := parse(data)
	if err != nil {
		return message{}, err
	}
	m := message{id: text(o, "id")}
	if m.id == "" {
		return message{}, ErrProtocol
	}
	switch o["type"] {
	case "ask":
		m.ask = true
		if len(o) != 3 {
			return message{}, ErrProtocol
		}
		m.req, m.err = decodeQuestion(o["question"])
	case "reply":
		delete(o, "type")
		delete(o, "id")
		m.answer, m.err = decodeResult(o)
	case "error":
		fault, _ := o["error"].(object)
		code := text(fault, "code")
		msg, ok := fault["message"].(string)
		if len(o) != 3 || len(fault) != 2 || code == "" || !ok {
			return message{}, ErrProtocol
		}
		m.err = remoteFailure(code, msg)
	default:
		return message{}, ErrProtocol
	}
	return m, nil
}

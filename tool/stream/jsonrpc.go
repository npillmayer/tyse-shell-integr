package stream

import (
	"encoding/json"
	"strconv"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

const askMethod = "interaction.ask"

type jsonRPC struct{}

func (jsonRPC) encode(m message) ([]byte, error) {
	o := object{"jsonrpc": "2.0", "id": m.id}
	if m.ask {
		q, err := encodeQuestion(m.req)
		if err != nil {
			return nil, err
		}
		o["method"] = askMethod
		o["params"] = object{"question": q}
	} else if result, fault := encodeResult(m); fault != nil {
		o["error"] = object{"code": fault.number, "message": fault.message}
	} else {
		o["result"] = result
	}
	return json.Marshal(o)
}

func (jsonRPC) decode(data []byte) (message, error) {
	o, err := parse(data)
	if err != nil {
		return message{}, err
	}
	m := message{id: text(o, "id")}
	if o["jsonrpc"] != "2.0" || m.id == "" {
		return message{}, ErrProtocol
	}
	if method, ok := o["method"].(string); ok {
		m.ask = true
		params, _ := o["params"].(object)
		delete(o, "params")
		switch {
		case len(o) != 3:
			return message{}, ErrProtocol
		case method != askMethod:
			m.err = errMethod
		case len(params) != 1:
			m.err = tool.ErrInvalidQuestion
		default:
			m.req, m.err = decodeQuestion(params["question"])
		}
		return m, nil
	}
	// A reply contains exactly one of result and error.
	if len(o) != 3 {
		return message{}, ErrProtocol
	}
	if result, ok := o["result"]; ok {
		m.answer, m.err = decodeResult(result)
		return m, nil
	}
	fault, _ := o["error"].(object)
	number, _ := fault["code"].(json.Number)
	code, err := strconv.Atoi(number.String())
	msg, ok := fault["message"].(string)
	if err != nil || !ok {
		return message{}, ErrProtocol
	}
	m.err = remoteFailure(code, msg)
	return m, nil
}

package muse

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

// The tunnel carries two protobuf layers. The inner one frames a logical
// message into Noise transport messages (ingress_rev_proxy.NoiseTransportFrame),
// the outer one multiplexes HTTP-shaped requests over the tunnel
// (hatch.noise.ServiceRequest / ServiceResponse / ServiceFrame).
const (
	maxFramePayload = 65489
	maxFrameChunks  = 256
	maxInboundFrame = 4 << 20
	maxPendingSets  = 16
)

var errFrame = errors.New("muse noise frame")

func encodeTransportFrame(chunkID uint64, index, total uint32, payload []byte) []byte {
	out := protowire.AppendTag(nil, 1, protowire.VarintType)
	out = protowire.AppendVarint(out, chunkID)
	out = protowire.AppendTag(out, 2, protowire.VarintType)
	out = protowire.AppendVarint(out, uint64(index))
	out = protowire.AppendTag(out, 3, protowire.VarintType)
	out = protowire.AppendVarint(out, uint64(total))
	out = protowire.AppendTag(out, 4, protowire.BytesType)
	out = protowire.AppendBytes(out, payload)
	return out
}

type transportFrame struct {
	chunkID uint64
	index   uint32
	total   uint32
	payload []byte
}

func decodeTransportFrame(raw []byte) (transportFrame, error) {
	var frame transportFrame
	for len(raw) > 0 {
		number, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return frame, fmt.Errorf("%w: tag: %v", errFrame, protowire.ParseError(n))
		}
		raw = raw[n:]
		if typ == protowire.VarintType && number >= 1 && number <= 3 {
			value, size := protowire.ConsumeVarint(raw)
			if size < 0 {
				return frame, fmt.Errorf("%w: varint: %v", errFrame, protowire.ParseError(size))
			}
			raw = raw[size:]
			switch number {
			case 1:
				frame.chunkID = value
			case 2:
				frame.index = uint32(value)
			case 3:
				frame.total = uint32(value)
			}
			continue
		}
		if number == 4 && typ == protowire.BytesType {
			value, size := protowire.ConsumeBytes(raw)
			if size < 0 {
				return frame, fmt.Errorf("%w: payload: %v", errFrame, protowire.ParseError(size))
			}
			frame.payload = value
			raw = raw[size:]
			continue
		}
		size := protowire.ConsumeFieldValue(number, typ, raw)
		if size < 0 {
			return frame, fmt.Errorf("%w: field %d: %v", errFrame, number, protowire.ParseError(size))
		}
		raw = raw[size:]
	}
	if frame.total == 0 {
		frame.total = 1
	}
	return frame, nil
}

type header struct {
	key   string
	value string
}

type appRequest struct {
	verb    string
	path    string
	headers []header
	body    []byte
}

type appResponse struct {
	status  int
	headers []header
	body    []byte
	endBody bool
}

type serviceFrame struct {
	streamID     int64
	request      *appRequest
	response     *appResponse
	hasBodyChunk bool
	bodyChunk    []byte
	chunkEnd     bool
	reset        bool
	resetCode    int
	resetText    string
}

// encodeServiceRequest wraps one ServiceFrame in the ServiceRequest envelope.
// service 0 (daemon) is the proto3 default and is therefore omitted.
func encodeServiceRequest(service int, frame serviceFrame) []byte {
	var out []byte
	if service != 0 {
		out = protowire.AppendTag(out, 1, protowire.VarintType)
		out = protowire.AppendVarint(out, uint64(service))
	}
	out = protowire.AppendTag(out, 2, protowire.BytesType)
	out = protowire.AppendBytes(out, encodeServiceFrame(frame))
	return out
}

func encodeServiceFrame(frame serviceFrame) []byte {
	out := protowire.AppendTag(nil, 1, protowire.VarintType)
	out = protowire.AppendVarint(out, uint64(frame.streamID))
	if frame.request != nil {
		out = protowire.AppendTag(out, 2, protowire.BytesType)
		out = protowire.AppendBytes(out, encodeAppRequest(frame.request))
	}
	return out
}

func encodeAppRequest(request *appRequest) []byte {
	out := protowire.AppendTag(nil, 1, protowire.BytesType)
	out = protowire.AppendString(out, request.verb)
	out = protowire.AppendTag(out, 2, protowire.BytesType)
	out = protowire.AppendString(out, request.path)
	for _, item := range request.headers {
		out = protowire.AppendTag(out, 3, protowire.BytesType)
		out = protowire.AppendBytes(out, encodeHeader(item))
	}
	if len(request.body) > 0 {
		out = protowire.AppendTag(out, 4, protowire.BytesType)
		out = protowire.AppendBytes(out, request.body)
	}
	out = protowire.AppendTag(out, 5, protowire.VarintType)
	out = protowire.AppendVarint(out, 1)
	return out
}

func encodeHeader(item header) []byte {
	out := protowire.AppendTag(nil, 1, protowire.BytesType)
	out = protowire.AppendString(out, item.key)
	out = protowire.AppendTag(out, 2, protowire.BytesType)
	out = protowire.AppendString(out, item.value)
	return out
}

// decodeServiceResponse unwraps the ServiceResponse envelope and returns the
// single ServiceFrame it carries.
func decodeServiceResponse(raw []byte) (serviceFrame, error) {
	var frame serviceFrame
	for len(raw) > 0 {
		number, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return frame, fmt.Errorf("%w: envelope tag: %v", errFrame, protowire.ParseError(n))
		}
		raw = raw[n:]
		if number == 1 && typ == protowire.BytesType {
			value, size := protowire.ConsumeBytes(raw)
			if size < 0 {
				return frame, fmt.Errorf("%w: envelope payload: %v", errFrame, protowire.ParseError(size))
			}
			return decodeServiceFrame(value)
		}
		size := protowire.ConsumeFieldValue(number, typ, raw)
		if size < 0 {
			return frame, fmt.Errorf("%w: envelope field %d: %v", errFrame, number, protowire.ParseError(size))
		}
		raw = raw[size:]
	}
	return frame, fmt.Errorf("%w: envelope without payload", errFrame)
}

func decodeServiceFrame(raw []byte) (serviceFrame, error) {
	var frame serviceFrame
	for len(raw) > 0 {
		number, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return frame, fmt.Errorf("%w: service tag: %v", errFrame, protowire.ParseError(n))
		}
		raw = raw[n:]
		switch {
		case number == 1 && typ == protowire.VarintType:
			value, size := protowire.ConsumeVarint(raw)
			if size < 0 {
				return frame, fmt.Errorf("%w: stream id: %v", errFrame, protowire.ParseError(size))
			}
			frame.streamID = int64(value)
			raw = raw[size:]
		case number >= 2 && number <= 5 && typ == protowire.BytesType:
			value, size := protowire.ConsumeBytes(raw)
			if size < 0 {
				return frame, fmt.Errorf("%w: service field %d: %v", errFrame, number, protowire.ParseError(size))
			}
			raw = raw[size:]
			switch number {
			case 2:
				request, err := decodeAppRequest(value)
				if err != nil {
					return frame, err
				}
				frame.request = &request
			case 3:
				response, err := decodeAppResponse(value)
				if err != nil {
					return frame, err
				}
				frame.response = &response
			case 4:
				chunk, end, err := decodeBodyChunk(value)
				if err != nil {
					return frame, err
				}
				frame.hasBodyChunk, frame.bodyChunk, frame.chunkEnd = true, chunk, end
			case 5:
				code, reason, err := decodeReset(value)
				if err != nil {
					return frame, err
				}
				frame.reset, frame.resetCode, frame.resetText = true, code, reason
			}
		default:
			size := protowire.ConsumeFieldValue(number, typ, raw)
			if size < 0 {
				return frame, fmt.Errorf("%w: service field %d: %v", errFrame, number, protowire.ParseError(size))
			}
			raw = raw[size:]
		}
	}
	return frame, nil
}

func decodeAppRequest(raw []byte) (appRequest, error) {
	var request appRequest
	err := eachMessage(raw, func(number protowire.Number, typ protowire.Type, value []byte) error {
		switch {
		case number == 1 && typ == protowire.BytesType:
			request.verb = string(value)
		case number == 2 && typ == protowire.BytesType:
			request.path = string(value)
		case number == 3 && typ == protowire.BytesType:
			item, err := decodeHeader(value)
			if err != nil {
				return err
			}
			request.headers = append(request.headers, item)
		case number == 4 && typ == protowire.BytesType:
			request.body = value
		}
		return nil
	})
	return request, err
}

func decodeAppResponse(raw []byte) (appResponse, error) {
	var response appResponse
	err := eachMessage(raw, func(number protowire.Number, typ protowire.Type, value []byte) error {
		switch {
		case number == 1 && typ == protowire.VarintType:
			response.status = int(decodeVarint(value))
		case number == 2 && typ == protowire.BytesType:
			item, err := decodeHeader(value)
			if err != nil {
				return err
			}
			response.headers = append(response.headers, item)
		case number == 3 && typ == protowire.BytesType:
			response.body = value
		case number == 4 && typ == protowire.VarintType:
			response.endBody = decodeVarint(value) != 0
		}
		return nil
	})
	return response, err
}

func decodeBodyChunk(raw []byte) ([]byte, bool, error) {
	var data []byte
	var end bool
	err := eachMessage(raw, func(number protowire.Number, typ protowire.Type, value []byte) error {
		switch {
		case number == 1 && typ == protowire.BytesType:
			data = value
		case number == 2 && typ == protowire.VarintType:
			end = decodeVarint(value) != 0
		}
		return nil
	})
	return data, end, err
}

func decodeReset(raw []byte) (int, string, error) {
	var code int
	var reason string
	err := eachMessage(raw, func(number protowire.Number, typ protowire.Type, value []byte) error {
		switch {
		case number == 1 && typ == protowire.VarintType:
			code = int(decodeVarint(value))
		case number == 2 && typ == protowire.BytesType:
			reason = string(value)
		}
		return nil
	})
	return code, reason, err
}

func decodeHeader(raw []byte) (header, error) {
	var item header
	err := eachMessage(raw, func(number protowire.Number, typ protowire.Type, value []byte) error {
		switch {
		case number == 1 && typ == protowire.BytesType:
			item.key = string(value)
		case number == 2 && typ == protowire.BytesType:
			item.value = string(value)
		}
		return nil
	})
	return item, err
}

// eachMessage walks one protobuf message and hands every length-delimited or
// varint field value to visit. Unknown fields are skipped.
func eachMessage(raw []byte, visit func(protowire.Number, protowire.Type, []byte) error) error {
	for len(raw) > 0 {
		number, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return fmt.Errorf("%w: tag: %v", errFrame, protowire.ParseError(n))
		}
		raw = raw[n:]
		switch typ {
		case protowire.VarintType:
			value, size := protowire.ConsumeVarint(raw)
			if size < 0 {
				return fmt.Errorf("%w: varint: %v", errFrame, protowire.ParseError(size))
			}
			raw = raw[size:]
			var encoded [10]byte
			if err := visit(number, typ, protowire.AppendVarint(encoded[:0], value)); err != nil {
				return err
			}
		case protowire.BytesType:
			value, size := protowire.ConsumeBytes(raw)
			if size < 0 {
				return fmt.Errorf("%w: bytes: %v", errFrame, protowire.ParseError(size))
			}
			raw = raw[size:]
			if err := visit(number, typ, value); err != nil {
				return err
			}
		default:
			size := protowire.ConsumeFieldValue(number, typ, raw)
			if size < 0 {
				return fmt.Errorf("%w: field %d: %v", errFrame, number, protowire.ParseError(size))
			}
			raw = raw[size:]
		}
	}
	return nil
}

func decodeVarint(encoded []byte) uint64 {
	value, _ := protowire.ConsumeVarint(encoded)
	return value
}

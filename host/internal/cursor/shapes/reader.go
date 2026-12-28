package shapes

import "github.com/lucideproxy/opendesk/host/internal/cursor"

const rememberedShapes = 32

type reader struct {
	read       func(*Look) error
	scale      Scaler
	shown      *Look
	spare      *Look
	shape      *cursor.Shape
	remembered map[fingerprint]*cursor.Shape
	order      []fingerprint
}

func newReader(read func(*Look) error, scale Scaler) *reader {
	return &reader{
		read:       read,
		scale:      scale,
		shown:      NewLook(),
		spare:      NewLook(),
		remembered: map[fingerprint]*cursor.Shape{},
	}
}

func (r *reader) current() (*cursor.Shape, error) {
	if err := r.read(r.spare); err != nil {
		return nil, err
	}
	if r.shape != nil && r.spare.equal(r.shown) {
		return r.shape, nil
	}
	shape, err := r.recall(r.spare)
	if err != nil {
		return nil, err
	}
	r.shown, r.spare, r.shape = r.spare, r.shown, shape
	return shape, nil
}

func (r *reader) recall(l *Look) (*cursor.Shape, error) {
	key := l.fingerprint()
	if shape, known := r.remembered[key]; known {
		return shape, nil
	}
	shape, err := Encode(l, r.scale)
	if err != nil {
		return nil, err
	}
	if len(r.order) == rememberedShapes {
		delete(r.remembered, r.order[0])
		r.order = r.order[1:]
	}
	r.remembered[key] = shape
	r.order = append(r.order, key)
	return shape, nil
}

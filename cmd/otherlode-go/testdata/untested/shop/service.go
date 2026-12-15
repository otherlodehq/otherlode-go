package shop

import "errors"

type Service struct{ placed []string }

func (s *Service) Place(id string) error {
	check := func() bool { return id != "" }
	if !check() {
		return errors.New("empty id")
	}
	s.placed = append(s.placed, id)
	return nil
}

func (s *Service) Cancel(id string) {
	s.placed = nil
}

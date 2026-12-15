package shop

var Alias = ThroughAlias

func CallExport() int { return CalledByExport() }

func (s *Service) OnlyInTests() int { return s.CalledByExportMethod() }

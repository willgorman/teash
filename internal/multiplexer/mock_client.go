package multiplexer

// MockClient implements Client for testing purposes.
type MockClient struct {
	NameValue        string
	AvailableFunc    func() bool
	OpenSSHPanesFunc func(title string, cmds [][]string) error
}

func (m *MockClient) Name() string {
	if m.NameValue != "" {
		return m.NameValue
	}
	return "mock"
}

func (m *MockClient) Available() bool {
	if m.AvailableFunc != nil {
		return m.AvailableFunc()
	}
	return false
}

func (m *MockClient) OpenSSHPanes(title string, cmds [][]string) error {
	if m.OpenSSHPanesFunc != nil {
		return m.OpenSSHPanesFunc(title, cmds)
	}
	return nil
}

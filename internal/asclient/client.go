package asclient

type ASClient struct {
	api ClientWithResponsesInterface
}

func New(address string) (*ASClient, error) {
	api, err := NewClientWithResponses(address)
	if err != nil {
		return nil, err
	}
	return &ASClient{api: api}, nil
}

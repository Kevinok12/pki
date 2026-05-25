package pcmclient

type PCMClient struct {
	api ClientWithResponsesInterface
}

func New(address string) (*PCMClient, error) {
	api, err := NewClientWithResponses(address)
	if err != nil {
		return nil, err
	}
	return &PCMClient{api: api}, nil
}

package app

import (
	"testing"

	"yingce/backend/internal/model"
)

func TestProtocolRequestReferenceDurations(t *testing.T) {
	request := protocolRequestFromInput(canvasGenerationInput{
		Mode: "video",
		ReferenceImages: []providerMedia{
			{URL: "https://media.example/still.jpg", Width: 1920, Height: 1080},
			{URL: "https://media.example/animated.webp", DurationMs: 850},
		},
		ReferenceVideos: []providerMedia{{URL: "https://media.example/clip.mp4", DurationMs: 14350}},
		ReferenceAudios: []providerMedia{{URL: "https://media.example/sound.wav", DurationMs: 2000}},
	})
	still := request.Images[0].Metadata
	if _, ok := still["durationMs"]; ok || still["width"] != 1920 || still["height"] != 1080 {
		t.Fatalf("unexpected still metadata: %v", still)
	}
	if request.Images[1].Metadata["durationMs"] != int64(850) || request.Videos[0].Metadata["durationMs"] != int64(14350) || request.Audios[0].Metadata["durationMs"] != int64(2000) {
		t.Fatal("timed media lost its duration")
	}
}

func TestProtocolRequestFromInputUsesConfiguredBase64ForOpenAIImage(t *testing.T) {
	request := protocolRequestFromInput(canvasGenerationInput{
		Mode: "image",
		Config: providerConfig{
			InterfaceType: string(model.ChannelInterfaceOpenAIImage),
			ImageParameters: map[string]any{
				"size": "1024x1024",
			},
		},
		ImageCapability: &ImageCapabilityConfig{
			ResponseFormat: ParameterSupport{Supported: true, Default: "b64_json"},
		},
	})

	if got := request.ProviderOptions[string(model.ChannelInterfaceOpenAIImage)]["response_format"]; got != "b64_json" {
		t.Fatalf("response_format = %#v, want b64_json", got)
	}
}

func TestProtocolRequestFromInputOmitsAutomaticOpenAIImageFormat(t *testing.T) {
	request := protocolRequestFromInput(canvasGenerationInput{
		Mode: "image",
		Config: providerConfig{
			InterfaceType:   string(model.ChannelInterfaceOpenAIImage),
			ImageParameters: map[string]any{"size": "1024x1024"},
		},
		ImageCapability: &ImageCapabilityConfig{
			ResponseFormat: ParameterSupport{Supported: true, Default: "auto"},
		},
	})

	if _, ok := request.ProviderOptions[string(model.ChannelInterfaceOpenAIImage)]["response_format"]; ok {
		t.Fatal("response_format should be omitted when the model default is auto")
	}
}

func TestProtocolRequestFromInputKeepsURLForUnsupportedOpenAIImageFormat(t *testing.T) {
	request := protocolRequestFromInput(canvasGenerationInput{
		Mode:   "image",
		Config: providerConfig{InterfaceType: string(model.ChannelInterfaceOpenAIImage)},
		ImageCapability: &ImageCapabilityConfig{
			ResponseFormat: ParameterSupport{Supported: false},
		},
	})

	if _, ok := request.ProviderOptions[string(model.ChannelInterfaceOpenAIImage)]["response_format"]; ok {
		t.Fatal("response_format should be omitted when the capability is unsupported")
	}
}

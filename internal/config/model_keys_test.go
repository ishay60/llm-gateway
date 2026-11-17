package config

import "testing"

// Observed on 2026-11-17 by loading config.example.yaml with Load(): the routing.models keys came
// back as "gpt-4", "gpt-4-turbo", "gpt-3" (provider ""), "claude-3-opus", ... — "gpt-3.5-turbo" is
// split on the dot because viper uses "." as its key delimiter. Any model name with a dot
// (gpt-3.5-turbo, gpt-4.1, claude-3.5-...) silently loses its routing and cost config.

func TestLoad_ModelNamesWithDotsSurvive(t *testing.T) {
	t.Skip("TODO: Load(\"../../config.example.yaml\") must contain key \"gpt-3.5-turbo\" with provider \"openai\". " +
		"Options: viper.NewWithOptions(viper.KeyDelimiter(\"::\")), or make models a list with a name field")
}

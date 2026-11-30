package domain

import "time"

// Credential is an existing Amara award and its verification provenance.
type Credential struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Crest             string    `json:"crest,omitempty"`
	Skill             string    `json:"skill"`
	Issuer            string    `json:"issuer,omitempty"`
	Level             string    `json:"level,omitempty"`
	DefinitionVersion *int      `json:"definitionVersion,omitempty"`
	AwardedAt         time.Time `json:"awardedAt"`
}

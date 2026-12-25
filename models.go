package main

type Delegation struct {
	Name       string  `json:"Name"`
	NameAr     string  `json:"NameAr"`
	Value      string  `json:"Value"`
	PostalCode string  `json:"PostalCode"`
	Latitude   float64 `json:"Latitude"`
	Longitude  float64 `json:"Longitude"`
}

type Municipality struct {
	Name        string       `json:"Name"`
	NameAr      string       `json:"NameAr"`
	Value       string       `json:"Value"`
	Delegations []Delegation `json:"Delegations"`
}

type municipalityName struct {
	Name   string `json:"Name"`
	NameAr string `json:"NameAr"`
}
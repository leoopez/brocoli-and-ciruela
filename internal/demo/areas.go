package demo

// Areas are the places demo data can be generated in, by key.
var Areas = map[string]Area{"mexico-city": MexicoCity}

// Area is a city to fill with demo members, their items and associations.
type Area struct {
	Key     string // in demo emails, so each area's users are told apart
	City    string
	Country string // ISO 3166-1 alpha-2
	// Owners live within about 600 m of one of these, spread evenly.
	Neighborhoods []Point
	Associations  []Association
}

type Point struct {
	Name     string
	Lat, Lng float64
}

// Association is a demo association, what it asks for, and what its shop
// offers. Unverified ones are left pending, for staff to review.
type Association struct {
	Name     string
	At       Point
	Verified bool
	Needs    []Need
	Listings []Listing
}

// Listing is an item in a demo association's shop, at a symbolic price.
type Listing struct {
	Category, Title, Description, Species, Condition string
	Size                                             string // "" if not sized
	Quantity                                         int
	PriceCents                                       int // 0 is free
}

type Need struct {
	Category, Title, Species, Urgency string
	Size                              string // "" for any size
	Quantity                          int
}

// MexicoCity is Ciudad de México. Neighbourhood centres are approximate; all
// names of people and associations are made up.
var MexicoCity = Area{
	Key:     "mexico-city",
	City:    "Ciudad de México",
	Country: "MX",
	Neighborhoods: []Point{
		{"Roma Norte", 19.4194, -99.1617},
		{"Condesa", 19.4115, -99.1735},
		{"Juárez", 19.4270, -99.1600},
		{"Centro Histórico", 19.4326, -99.1332},
		{"Polanco", 19.4330, -99.1950},
		{"Del Valle", 19.3850, -99.1650},
		{"Narvarte", 19.3960, -99.1530},
		{"Escandón", 19.4030, -99.1810},
		{"Nápoles", 19.3930, -99.1760},
		{"Doctores", 19.4180, -99.1460},
		{"Santa María la Ribera", 19.4510, -99.1590},
		{"Portales", 19.3690, -99.1480},
		{"Coyoacán", 19.3500, -99.1620},
		{"San Ángel", 19.3460, -99.1900},
		{"Tlalpan", 19.2940, -99.1700},
		{"Coapa", 19.3000, -99.1300},
		{"Iztapalapa", 19.3550, -99.0900},
		{"Azcapotzalco", 19.4840, -99.1860},
		{"Lindavista", 19.4900, -99.1300},
		{"Xochimilco", 19.2620, -99.1040},
	},
	Associations: []Association{
		{
			Name: "Refugio Huellitas Roma", At: Point{"Roma Norte", 19.4170, -99.1590}, Verified: true,
			Needs: []Need{
				{Category: "beds", Title: "Camas para perros adultos", Species: "dog", Urgency: "high", Size: "l", Quantity: 6},
				{Category: "leashes", Title: "Correas para paseos", Species: "dog", Urgency: "normal", Quantity: 10},
			},
			Listings: []Listing{
				{Category: "collars", Title: "Collar de cuero para perro mediano", Description: "Donado, casi sin uso.", Species: "dog", Condition: "like_new", Size: "m", Quantity: 3, PriceCents: 4000},
				{Category: "bowls", Title: "Plato doble de plástico", Species: "any", Condition: "good", Quantity: 6, PriceCents: 2000},
				{Category: "toys", Title: "Pelota de hule", Species: "dog", Condition: "new", Quantity: 10, PriceCents: 0},
			},
		},
		{
			Name: "Casa Gatuna Narvarte", At: Point{"Narvarte", 19.3985, -99.1555}, Verified: true,
			Needs: []Need{
				{Category: "litter", Title: "Areneros", Species: "cat", Urgency: "high", Quantity: 8},
				{Category: "carriers", Title: "Transportadoras para visitas al veterinario", Species: "cat", Urgency: "normal", Quantity: 4},
				{Category: "toys", Title: "Juguetes y rascadores", Species: "cat", Urgency: "low", Quantity: 15},
			},
			Listings: []Listing{
				{Category: "beds", Title: "Cama tipo cueva para gato", Description: "Lavada y desinfectada.", Species: "cat", Condition: "good", Size: "one_size", Quantity: 2, PriceCents: 8000},
				{Category: "grooming", Title: "Cepillo de cerdas suaves", Species: "cat", Condition: "new", Quantity: 5, PriceCents: 3000},
			},
		},
		{
			Name: "Albergue Patas Felices", At: Point{"Coyoacán", 19.3470, -99.1600}, Verified: false,
			Needs: []Need{
				{Category: "bowls", Title: "Platos de acero", Species: "any", Urgency: "normal", Quantity: 20},
				{Category: "collars", Title: "Collares para cachorros", Species: "dog", Urgency: "normal", Size: "s", Quantity: 12},
			},
		},
		{
			Name: "Rescate Canino del Sur", At: Point{"Tlalpan", 19.2900, -99.1650}, Verified: true,
			Needs: []Need{
				{Category: "crates", Title: "Jaulas plegables para traslados", Species: "dog", Urgency: "high", Quantity: 3},
				{Category: "clothing", Title: "Suéteres para perros pequeños", Species: "dog", Urgency: "normal", Size: "xs", Quantity: 10},
			},
			Listings: []Listing{
				{Category: "harnesses", Title: "Pechera acolchada", Species: "dog", Condition: "good", Size: "l", Quantity: 2, PriceCents: 6000},
				{Category: "carriers", Title: "Transportadora de plástico mediana", Description: "Tiene un rayón en la puerta, funciona bien.", Species: "any", Condition: "fair", Size: "m", Quantity: 1, PriceCents: 15000},
			},
		},
		{
			Name: "Refugio Bigotes Azcapotzalco", At: Point{"Azcapotzalco", 19.4815, -99.1830}, Verified: false,
			Needs: []Need{
				{Category: "grooming", Title: "Cepillos y cortaúñas", Species: "any", Urgency: "low", Quantity: 6},
				{Category: "other", Title: "Jaulas para aves y roedores", Species: "other", Urgency: "normal", Quantity: 4},
			},
		},
	},
}

// What demo owners give away. Titles are in Spanish, for Mexico City.
var itemTemplates = []itemTemplate{
	{"beds", "Cama para perro mediana", "Funda lavable, poco uso.", "dog", "m"},
	{"beds", "Cama redonda para gato", "", "cat", "one_size"},
	{"beds", "Colchoneta para perro grande", "Se le quita la funda para lavar.", "dog", "l"},
	{"collars", "Collar de nylon ajustable", "", "dog", "s"},
	{"collars", "Collar con cascabel para gato", "", "cat", "one_size"},
	{"harnesses", "Arnés acolchado", "Mi perro creció y ya no le queda.", "dog", "l"},
	{"harnesses", "Arnés para gato con correa", "", "cat", "s"},
	{"leashes", "Correa retráctil de 5 m", "", "dog", ""},
	{"leashes", "Correa de cuero", "", "dog", ""},
	{"bowls", "Plato doble de acero inoxidable", "", "any", ""},
	{"bowls", "Bebedero automático", "Funciona bien, solo necesita filtro nuevo.", "any", ""},
	{"toys", "Pelotas de goma", "", "dog", ""},
	{"toys", "Rascador para gato", "Tiene algo de uso, pero está firme.", "cat", ""},
	{"toys", "Juguetes de cuerda", "", "dog", ""},
	{"carriers", "Transportadora para gato", "", "cat", "m"},
	{"carriers", "Mochila transportadora", "", "cat", "s"},
	{"crates", "Jaula plegable para perro grande", "", "dog", "xl"},
	{"clothing", "Suéter para perro pequeño", "", "dog", "xs"},
	{"clothing", "Impermeable para perro", "", "dog", "m"},
	{"grooming", "Cepillo deslanador", "", "any", ""},
	{"grooming", "Cortaúñas para mascotas", "", "any", ""},
	{"litter", "Arenero con tapa", "", "cat", ""},
	{"other", "Jaula para periquitos", "Incluye comedero y bebedero.", "bird", ""},
	{"other", "Pecera de 40 litros", "", "fish", ""},
	{"other", "Jaula para hámster", "", "small_mammal", ""},
}

type itemTemplate struct {
	Category, Title, Description, Species, Size string
}

var (
	firstNames = []string{
		"Mariana", "José", "Lucía", "Diego", "Fernanda", "Carlos", "Valeria", "Luis", "Sofía", "Miguel",
		"Daniela", "Alejandro", "Camila", "Jorge", "Ximena", "Ricardo", "Paola", "Andrés", "Renata", "Emilio",
	}
	lastInitials = []string{"G.", "H.", "M.", "L.", "R.", "S.", "P.", "C.", "T.", "V.", "N.", "O."}
	conditions   = []string{"new", "like_new", "good", "good", "fair"} // good is most common
)

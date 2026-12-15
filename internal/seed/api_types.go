package seed

// Minimal views of the API resources the seeder reads (docs/api.md). Only
// the fields it needs are declared; the server's full contract is richer.

type idRef struct {
	ID string `json:"id"`
}

type apiMe struct {
	User struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	} `json:"user"`
	Permissions []string `json:"permissions"`
	CSRFToken   string   `json:"csrf_token"`
}

type apiNamed struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type apiUser struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

type apiAsset struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	Name        string  `json:"name"`
	Status      string  `json:"status"`
	ParentID    *string `json:"parent_id"`
	ExternalRef *string `json:"external_ref"`
	Agent       *struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Online bool   `json:"online"`
	} `json:"agent"`
}

type apiSubnet struct {
	ID   string `json:"id"`
	CIDR string `json:"cidr"`
}

type apiAddress struct {
	ID      string `json:"id"`
	Address string `json:"address"`
}

type apiPool struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	ExternalRef *string `json:"external_ref"`
	Asset       *idRef  `json:"asset"`
}

type apiAgent struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Online bool   `json:"online"`
	Asset  idRef  `json:"asset"`
}

type apiIntegration struct {
	ID         string  `json:"id"`
	Type       string  `json:"type"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	WebhookURL *string `json:"webhook_url"`
}

type apiToken struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Kind      string  `json:"kind"`
	RevokedAt *string `json:"revoked_at"`
}

type apiTopoNode struct {
	ID     string  `json:"id"`
	Type   string  `json:"type"`
	Label  string  `json:"label"`
	Parent *string `json:"parent"`
	RefID  *string `json:"ref_id"`
}

type apiGraph struct {
	Nodes []apiTopoNode `json:"nodes"`
	Edges []struct {
		Source string `json:"source"`
		Target string `json:"target"`
		Type   string `json:"type"`
	} `json:"edges"`
}

// Package docker pilote le service externe : le démon Docker Engine, via son API HTTP/JSON.
// Le client ne lance aucune commande shell : il envoie des requêtes HTTP au démon.
package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

var (
	// ErrNotFound : le conteneur n'existe pas côté Docker (404).
	ErrNotFound = errors.New("conteneur introuvable")
	// ErrState : le conteneur est déjà dans l'état demandé (304 côté Docker).
	ErrState = errors.New("le conteneur est déjà dans cet état")
)

// Client parle à Docker Engine.
type Client struct {
	base string
	http *http.Client
}

// New accepte unix:///chemin/du.sock (socket local, Linux) ou http://hôte:port (démon exposé ou faux serveur de test).
func New(host string) *Client {
	c := &Client{http: &http.Client{}}
	if path, ok := strings.CutPrefix(host, "unix://"); ok {
		c.base = "http://docker" // nom d'hôte factice : seule la socket compte
		c.http.Transport = &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", path)
			},
		}
	} else {
		c.base = strings.TrimRight(host, "/")
	}
	return c
}

func (c *Client) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.http.Do(req)
}

// CreateContainer crée un conteneur sans le démarrer et renvoie son identifiant Docker.
func (c *Client) CreateContainer(ctx context.Context, name, image string, port int) (string, error) {
	key := fmt.Sprintf("%d/tcp", port)
	body := map[string]any{
		"Image":        image,
		"ExposedPorts": map[string]any{key: map[string]any{}},
		// Publication du port sur l'hôte : sans cela, le service ne serait pas joignable.
		"HostConfig": map[string]any{
			"PortBindings": map[string]any{
				key: []map[string]string{{"HostPort": strconv.Itoa(port)}},
			},
		},
	}
	resp, err := c.do(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(name), body)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return "", apiError("create", resp)
	}
	var out struct {
		ID string `json:"Id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// Start démarre un conteneur existant.
func (c *Client) Start(ctx context.Context, id string) error {
	return c.action(ctx, id, "start")
}

// Stop arrête un conteneur en cours d'exécution.
func (c *Client) Stop(ctx context.Context, id string) error {
	return c.action(ctx, id, "stop")
}

// Remove supprime un conteneur (même s'il tourne encore, grâce à force=true).
func (c *Client) Remove(ctx context.Context, id string) error {
	resp, err := c.do(ctx, http.MethodDelete, "/containers/"+url.PathEscape(id)+"?force=true", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil
	case http.StatusNotFound:
		return ErrNotFound
	default:
		return apiError("remove", resp)
	}
}

func (c *Client) action(ctx context.Context, id, verb string) error {
	resp, err := c.do(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/"+verb, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil
	case http.StatusNotModified:
		return ErrState
	case http.StatusNotFound:
		return ErrNotFound
	default:
		return apiError(verb, resp)
	}
}

// apiError résume une réponse d'erreur du démon (statut + début du message).
func apiError(op string, resp *http.Response) error {
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("docker %s : statut %d : %s", op, resp.StatusCode, strings.TrimSpace(string(msg)))
}

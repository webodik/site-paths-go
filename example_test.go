package sitepaths_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	sitepaths "github.com/webodik/site-paths-go"
)

func ExampleWall() {
	// The site's routes, and its own way to say who is asking.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /admin/users", func(response http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(response, "rows")
	})
	isStaff := func(request *http.Request) bool {
		session, err := request.Cookie("session")
		return err == nil && session.Value == "of-the-staff"
	}

	wall := sitepaths.Wall(sitepaths.Options{Under: "/admin", Allow: isStaff})
	site := httptest.NewServer(wall(mux))
	defer site.Close()

	// A stranger asks for a route that is there and for one that is not.
	for _, path := range []string{"/admin/users", "/admin/no-such-route"} {
		answer, err := http.Get(site.URL + path)
		if err != nil {
			fmt.Println(err)
			return
		}
		answer.Body.Close()
		fmt.Println(path, answer.StatusCode)
	}
	// Output:
	// /admin/users 404
	// /admin/no-such-route 404
}

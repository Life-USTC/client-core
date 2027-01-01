package life_test

import (
	"context"
	"fmt"
	"log"
	"os"

	life "github.com/Life-USTC/client-core"
	"github.com/Life-USTC/client-core/school"
	"github.com/Life-USTC/client-core/server"
)

// Use a Life@USTC access token for private workspace requests.
func ExampleTodoService_Pages() {
	client, err := life.NewClient(life.Options{
		BaseURL: "https://life-ustc.tiankaima.dev",
		Token:   &server.BearerToken{Value: os.Getenv("LIFE_USTC_TOKEN")},
	})
	if err != nil {
		log.Fatal(err)
	}
	total := 0
	for page, err := range client.Workspace.Todos.Pages(context.Background(), life.TodoListOptions{}, 0) {
		if err != nil {
			log.Fatal(err)
		}
		total += len(page.Items)
	}
	fmt.Println(total)
}

// Use an existing USTC portal grant and a teaching identity to read semesters.
func ExampleNewCampus() {
	campus, err := life.NewCampus(life.CampusOptions{
		PortalToken: os.Getenv("USTC_PORTAL_TOKEN"),
		Identity:    school.ProgramUndergraduate,
	})
	if err != nil {
		log.Fatal(err)
	}
	terms, err := campus.Academic.Semesters(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	for _, term := range terms {
		fmt.Println(term.ID, term.Name())
	}
}

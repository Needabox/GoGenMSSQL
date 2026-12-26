package parser

import "testing"

func TestParseContent(t *testing.T) {
	input := `
-- name: GetCourseByID :one
EXEC dbo.GetCourseByID @course_id = @p1;

-- name: CreateCourse :one
EXEC dbo.CreateCourse
    @title = @p1,
    @slug = @p2,
    @description = @p3;

-- name: DeleteCourse :execrows
EXEC DeleteCourse @course_id = @p1;
`
	specs, err := ParseContent("db/queries/course.sql", input, "dbo")
	if err != nil {
		t.Fatalf("ParseContent failed: %v", err)
	}
	if len(specs) != 3 {
		t.Fatalf("expected 3 specs, got %d", len(specs))
	}
	if specs[0].Name != "GetCourseByID" || specs[0].Cmd != CmdOne || specs[0].Procedure != "GetCourseByID" {
		t.Fatalf("unexpected spec[0]: %+v", specs[0])
	}
	if len(specs[1].Bindings) != 3 || specs[1].Bindings[1].SPParamName != "@slug" || specs[1].Bindings[1].Placeholder != "p2" {
		t.Fatalf("unexpected spec[1] bindings: %+v", specs[1].Bindings)
	}
	if specs[2].Schema != "dbo" || specs[2].Cmd != CmdExecRows {
		t.Fatalf("unexpected spec[2]: %+v", specs[2])
	}
}

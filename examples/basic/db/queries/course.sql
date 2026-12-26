-- name: GetCourseByID :one
EXEC dbo.GetCourseByID @course_id = @p1;

-- name: ListCourses :many
EXEC dbo.ListCourses @search = @p1, @offset = @p2, @limit = @p3;

-- name: DeleteCourse :execrows
EXEC dbo.DeleteCourse @course_id = @p1;

-- name: GetCourseSummaryReport :one
EXEC dbo.GetCourseSummaryReport;

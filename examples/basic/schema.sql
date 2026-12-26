CREATE TABLE dbo.courses (
    id BIGINT IDENTITY(1,1) PRIMARY KEY,
    uuid UNIQUEIDENTIFIER NOT NULL DEFAULT NEWID(),
    title NVARCHAR(200) NOT NULL,
    price DECIMAL(18, 2) NOT NULL DEFAULT 0,
    created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(),
    deleted_at DATETIME2 NULL
);
GO

CREATE OR ALTER PROCEDURE dbo.GetCourseByID
    @course_id BIGINT
AS
BEGIN
    SET NOCOUNT ON;
    SELECT id, uuid, title, price, created_at, deleted_at
    FROM dbo.courses
    WHERE id = @course_id AND deleted_at IS NULL;
END;
GO

CREATE OR ALTER PROCEDURE dbo.ListCourses
    @search NVARCHAR(200) = NULL,
    @offset INT,
    @limit INT
AS
BEGIN
    SET NOCOUNT ON;
    SELECT id, uuid, title, price, created_at
    FROM dbo.courses
    WHERE deleted_at IS NULL
      AND (@search IS NULL OR title LIKE N'%' + @search + N'%')
    ORDER BY id DESC
    OFFSET @offset ROWS FETCH NEXT @limit ROWS ONLY;
END;
GO

CREATE OR ALTER PROCEDURE dbo.DeleteCourse
    @course_id BIGINT
AS
BEGIN
    UPDATE dbo.courses
    SET deleted_at = SYSUTCDATETIME()
    WHERE id = @course_id AND deleted_at IS NULL;
END;
GO

-- Example stored procedure using a #temp table (demonstrates overrides.procedures in mssqlgen.yaml)
CREATE OR ALTER PROCEDURE dbo.GetCourseSummaryReport
AS
BEGIN
    SET NOCOUNT ON;
    CREATE TABLE #summary (
        total_courses BIGINT NOT NULL,
        avg_price DECIMAL(18, 2) NULL
    );
    INSERT INTO #summary (total_courses, avg_price)
    SELECT COUNT_BIG(1), AVG(price) FROM dbo.courses WHERE deleted_at IS NULL;

    SELECT total_courses, avg_price FROM #summary;
END;
GO

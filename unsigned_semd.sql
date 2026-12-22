-- Количество неподписанных СЭМД текущего календарного дня для выбранного врача.
-- ФИО передается приложением в параметре @fio.
-- Статус 2 — неподписанный документ.

SELECT
    COUNT(*) AS UnsignedCount
FROM dbo.MedicalDocument AS md
INNER JOIN dbo.Worker AS w
    ON md.AuthorID_Ref = w.WorkerID
WHERE md.MedicalDocumentStatusID_Ref = 2
  AND w.WorkerName = @fio
  AND md.MedicalDocumentDate >= CONVERT(date, GETDATE())
  AND md.MedicalDocumentDate < DATEADD(day, 1, CONVERT(date, GETDATE()));

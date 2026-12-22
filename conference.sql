-- Незакрытые консилиумы текущего дня для выбранного ответственного врача.
-- ФИО передается приложением в параметре @fio.
-- Статус 1 — запись создана.

SELECT
    c.ConferenceID,
    c.ProtocolDate,
    c.ConferenceReason
FROM dbo.Conference AS c
INNER JOIN dbo.Worker AS w
    ON w.WorkerID = c.ChiefWorkerID_Ref
WHERE w.WorkerName = @fio
  AND c.RecordStatusID_Ref = 1
  AND c.ConferenceEnd = 0
  AND c.ProtocolDate >= CONVERT(date, GETDATE())
  AND c.ProtocolDate < DATEADD(day, 1, CONVERT(date, GETDATE()))
ORDER BY c.ProtocolDate, c.ConferenceID;

-- Выборка протоколов текущего дня, назначенных конкретному врачу.
-- ФИО передается приложением в параметре @fio.
-- ConferenceReason содержит повод консилиума.
-- При перезапуске клиента уведомления по записям текущего дня могут прийти повторно.
SELECT
    c.ConferenceID,
    c.ProtocolDate,
    c.ConferenceReason
FROM dbo.Conference AS c
INNER JOIN dbo.Worker AS w ON w.WorkerID = c.ChiefWorkerID_Ref
WHERE w.WorkerName = @fio
  AND c.ProtocolDate >= CONVERT(date, GETDATE())
  AND c.ProtocolDate < DATEADD(day, 1, CONVERT(date, GETDATE()))
ORDER BY c.ConferenceID;

-- Выборка консилиумов, назначенных конкретному врачу.
-- ФИО передается приложением в параметре @fio.
SELECT c.ConferenceID, c.ProtocolDate
FROM dbo.Conference AS c
INNER JOIN dbo.Worker AS w ON w.WorkerID = c.ChiefWorkerID_Ref
WHERE w.WorkerName = @fio
ORDER BY c.ConferenceID;

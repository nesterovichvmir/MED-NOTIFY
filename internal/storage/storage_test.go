package storage

import "testing"

func TestSaveAndLoad(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	original := Config{
		FIO:       "Тестовый Сотрудник",
		ServerURL: "https://example.local:8765",
		ClientKey: "test-client-key-123456789",
	}

	if err := Save(original); err != nil {
		t.Fatalf("ошибка сохранения: %v", err)
	}

	loaded, err := Load()
	if err != nil {
		t.Fatalf("ошибка загрузки: %v", err)
	}

	if loaded == nil {
		t.Fatal("настройки не найдены")
	}

	if loaded.FIO != original.FIO {
		t.Error("ФИО не совпадает")
	}

	if loaded.ServerURL != original.ServerURL {
		t.Error("адрес сервера не совпадает")
	}

	if loaded.ClientKey != original.ClientKey {
		t.Error("ключ после расшифровки не совпадает")
	}
}
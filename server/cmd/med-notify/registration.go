package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
)

const maxRegistrationBody = 8 * 1024

type employeeVerifier interface {
	VerifyEmployee(context.Context, string) (bool, error)
}

type employeeRegistrar interface {
	RegisterComputer(context.Context, string, int64) error
}

type registrationRequest struct {
	FIO             string `json:"fio"`
	Hostname        string `json:"hostname"`
	OSName          string `json:"os_name"`
	ClientVersion   string `json:"client_version"`
	ReplaceExisting bool   `json:"replace_existing"`
}

type registrationResponse struct {
	Success   bool   `json:"success"`
	ClientKey string `json:"client_key,omitempty"`
	Code      string `json:"code,omitempty"`
	Message   string `json:"message"`
}

func registrationHandler(
	db *sql.DB,
	verifier employeeVerifier,
	manager *ConnectionManager,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeRegistrationJSON(w, http.StatusMethodNotAllowed,
				registrationResponse{
					Success: false,
					Code:    "method_not_allowed",
					Message: "Разрешён только метод POST",
				})
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxRegistrationBody)

		var request registrationRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()

		if err := decoder.Decode(&request); err != nil {
			writeRegistrationJSON(w, http.StatusBadRequest,
				registrationResponse{
					Success: false,
					Code:    "invalid_request",
					Message: "Некорректный JSON-запрос",
				})
			return
		}

		var extra interface{}
		if err := decoder.Decode(&extra); err != io.EOF {
			writeRegistrationJSON(w, http.StatusBadRequest,
				registrationResponse{
					Success: false,
					Code:    "invalid_request",
					Message: "В запросе должны быть только одни JSON-данные",
				})
			return
		}

		if request.FIO == "" || request.Hostname == "" || request.OSName == "" {
			writeRegistrationJSON(w, http.StatusBadRequest,
				registrationResponse{
					Success: false,
					Code:    "missing_fields",
					Message: "ФИО, имя компьютера и ОС обязательны",
				})
			return
		}

		found, err := verifier.VerifyEmployee(r.Context(), request.FIO)
		if err != nil {
			writeRegistrationJSON(w, http.StatusServiceUnavailable,
				registrationResponse{
					Success: false,
					Code:    "verification_unavailable",
					Message: "Временно невозможно проверить сотрудника",
				})
			return
		}

		if !found {
			writeRegistrationJSON(w, http.StatusNotFound,
				registrationResponse{
					Success: false,
					Code:    "employee_not_found",
					Message: "Сотрудник не найден",
				})
			return
		}

		clientKey, computerID, err := RegisterComputerWithID(
			r.Context(),
			db,
			request.FIO,
			request.Hostname,
			request.OSName,
			request.ClientVersion,
		)

		if errors.Is(err, ErrDuplicateFIO) {
			if !request.ReplaceExisting {
				writeRegistrationJSON(w, http.StatusConflict,
					registrationResponse{
						Success: false,
						Code:    "already_registered",
						Message: "Для этого сотрудника компьютер уже зарегистрирован",
					})
				return
			}

			resetter, ok := verifier.(employeeResetter)
			if !ok {
				writeRegistrationJSON(w, http.StatusServiceUnavailable,
					registrationResponse{
						Success: false,
						Code:    "replacement_unavailable",
						Message: "Перенос регистрации временно недоступен",
					})
				return
			}

			oldComputerID, lookupErr := GetActiveComputerIDByFIO(
				r.Context(), db, request.FIO,
			)
			if lookupErr != nil {
				log.Printf("REGISTRATION: не удалось найти старую регистрацию %q: %v",
					request.FIO, lookupErr)
				writeRegistrationJSON(w, http.StatusInternalServerError,
					registrationResponse{
						Success: false,
						Code:    "replacement_failed",
						Message: "Не удалось найти старую регистрацию",
					})
				return
			}

			if err := resetter.ResetComputer(
				r.Context(), request.FIO, oldComputerID,
			); err != nil {
				log.Printf("REGISTRATION: n8n не подтвердил сброс компьютера %d: %v",
					oldComputerID, err)
				writeRegistrationJSON(w, http.StatusServiceUnavailable,
					registrationResponse{
						Success: false,
						Code:    "replacement_failed",
						Message: "Не удалось сбросить старую регистрацию. Попробуйте позже",
					})
				return
			}

			if err := DeleteComputer(r.Context(), db, oldComputerID); err != nil {
				log.Printf("REGISTRATION: ошибка удаления старого компьютера %d: %v",
					oldComputerID, err)
				writeRegistrationJSON(w, http.StatusInternalServerError,
					registrationResponse{
						Success: false,
						Code:    "replacement_failed",
						Message: "Не удалось завершить перенос регистрации",
					})
				return
			}

			if manager != nil {
				if oldClient, ok := manager.Get(oldComputerID); ok {
					oldClient.writeMu.Lock()
					_ = oldClient.Conn.Close()
					oldClient.writeMu.Unlock()
				}
			}

			log.Printf("REGISTRATION: старая регистрация компьютера %d (%s) перенесена",
				oldComputerID, request.FIO)

			clientKey, computerID, err = RegisterComputerWithID(
				r.Context(),
				db,
				request.FIO,
				request.Hostname,
				request.OSName,
				request.ClientVersion,
			)
		}

		if err != nil {
			log.Printf("REGISTRATION ERROR: %v", err)

			writeRegistrationJSON(w, http.StatusInternalServerError,
				registrationResponse{
					Success: false,
					Code:    "registration_failed",
					Message: "Не удалось зарегистрировать компьютер",
				})
			return
		}

		registrar, ok := verifier.(employeeRegistrar)
		if !ok {
			log.Printf(
				"REGISTRATION WARNING: n8n registrar недоступен для компьютера %d",
				computerID,
			)
		} else if err := registrar.RegisterComputer(
			r.Context(),
			request.FIO,
			computerID,
		); err != nil {
			log.Printf(
				"REGISTRATION WARNING: компьютер %d зарегистрирован в SQLite, но не удалось передать ID в n8n: %v",
				computerID,
				err,
			)
		}

		writeRegistrationJSON(w, http.StatusCreated,
			registrationResponse{
				Success:   true,
				ClientKey: clientKey,
				Message:   "Компьютер успешно зарегистрирован",
			})
	}
}

func writeRegistrationJSON(w http.ResponseWriter, status int, response registrationResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response)
}

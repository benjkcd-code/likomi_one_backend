package application

import (
	"context"
	"errors"
	"fmt"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var ErrTeacherSchoolAlreadyAssigned = errors.New("l'établissement est déjà rattaché au professeur")

type AddTeacherSchool struct {
	repository TeacherSchoolRepository
}

func NewAddTeacherSchool(repository TeacherSchoolRepository) (*AddTeacherSchool, error) {
	if repository == nil {
		return nil, errors.New("le repository des écoles du professeur est requis")
	}
	return &AddTeacherSchool{repository: repository}, nil
}

func (uc *AddTeacherSchool) Execute(
	ctx context.Context,
	principal Principal,
	code string,
) (TeacherSchool, error) {
	if !principal.IsAuthenticated() {
		return TeacherSchool{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return TeacherSchool{}, ErrTeacherRoleRequired
	}
	codeHash, err := domaine.HashTeacherCode(code)
	if err != nil {
		return TeacherSchool{}, ErrInvalidTeacherCode
	}
	school, err := uc.repository.AddTeacherSchool(ctx, principal.UserID(), codeHash)
	if errors.Is(err, domaine.ErrInvalidTeacherCode) || errors.Is(err, ErrInvalidTeacherCode) {
		return TeacherSchool{}, ErrInvalidTeacherCode
	}
	if err != nil {
		return TeacherSchool{}, fmt.Errorf("ajouter l'établissement au professeur: %w", err)
	}
	if school.ID == "" || school.Name == "" {
		return TeacherSchool{}, errors.New("l'établissement ajouté contient des informations incomplètes")
	}
	return school, nil
}

type ListTeacherSchools struct {
	repository TeacherSchoolRepository
}

func NewListTeacherSchools(repository TeacherSchoolRepository) (*ListTeacherSchools, error) {
	if repository == nil {
		return nil, errors.New("le repository des écoles du professeur est requis")
	}
	return &ListTeacherSchools{repository: repository}, nil
}

func (uc *ListTeacherSchools) Execute(
	ctx context.Context,
	principal Principal,
) ([]TeacherSchool, error) {
	if !principal.IsAuthenticated() {
		return nil, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return nil, ErrTeacherRoleRequired
	}
	schools, err := uc.repository.ListTeacherSchools(ctx, principal.UserID())
	if err != nil {
		return nil, fmt.Errorf("lire les établissements du professeur: %w", err)
	}
	if schools == nil {
		schools = []TeacherSchool{}
	}
	return schools, nil
}

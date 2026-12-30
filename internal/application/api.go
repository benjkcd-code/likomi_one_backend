package application

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	communication "github.com/amarie/likomi-one-backend/internal/modules/communication"
	communicationapplication "github.com/amarie/likomi-one-backend/internal/modules/communication/application"
	communicationpostgres "github.com/amarie/likomi-one-backend/internal/modules/communication/infrastructure/postgres"
	communicationhttp "github.com/amarie/likomi-one-backend/internal/modules/communication/transport/http"
	famille "github.com/amarie/likomi-one-backend/internal/modules/famille"
	familleapplication "github.com/amarie/likomi-one-backend/internal/modules/famille/application"
	famillepostgres "github.com/amarie/likomi-one-backend/internal/modules/famille/infrastructure/postgres"
	famillehttp "github.com/amarie/likomi-one-backend/internal/modules/famille/transport/http"
	identiteapplication "github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	identiteesmsafrica "github.com/amarie/likomi-one-backend/internal/modules/identite/infrastructure/esmsafrica"
	identitepostgres "github.com/amarie/likomi-one-backend/internal/modules/identite/infrastructure/postgres"
	identitehttp "github.com/amarie/likomi-one-backend/internal/modules/identite/transport/http"
	"github.com/amarie/likomi-one-backend/internal/plateforme/adminui"
	serveur "github.com/amarie/likomi-one-backend/internal/plateforme/serveur_http"
)

// NouveauRouteurAPI compose les routes techniques avec leurs dépendances.
func NouveauRouteurAPI(dependances Dependances) (http.Handler, error) {
	if dependances.BaseDeDonnees == nil {
		return nil, fmt.Errorf("le pool PostgreSQL est requis")
	}
	if dependances.DelaiVerificationBase <= 0 {
		return nil, fmt.Errorf("le délai de vérification PostgreSQL doit être positif")
	}

	repository, err := identitepostgres.NewRepository(dependances.BaseDeDonnees)
	if err != nil {
		return nil, fmt.Errorf("composer le repository identité: %w", err)
	}
	createStudentAccount, err := identiteapplication.NewCreateStudentAccount(repository, horloge.Systeme{})
	if err != nil {
		return nil, fmt.Errorf("composer la création de compte élève: %w", err)
	}
	createStudentAccountHandler, err := identitehttp.NewStudentAccountHandler(createStudentAccount, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer le endpoint de création de compte: %w", err)
	}
	createTeacherAccount, err := identiteapplication.NewCreateTeacherAccount(repository, horloge.Systeme{})
	if err != nil {
		return nil, fmt.Errorf("composer la création de compte professeur: %w", err)
	}
	createTeacherAccountHandler, err := identitehttp.NewTeacherAccountHandler(createTeacherAccount, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer le endpoint de création de compte professeur: %w", err)
	}
	teacherAccountRateLimiter, err := identitehttp.NewTeacherAccountRateLimiter(
		5,
		15*time.Minute,
		dependances.TrustProxyHeaders,
	)
	if err != nil {
		return nil, fmt.Errorf("composer la limitation des inscriptions professeur: %w", err)
	}
	limitedTeacherAccountHandler := teacherAccountRateLimiter.Middleware(createTeacherAccountHandler)
	sessionAuthenticator, err := identiteapplication.NewAuthenticateSession(
		repository,
		repository,
		repository,
		horloge.Systeme{},
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'authentification des sessions: %w", err)
	}
	requireSession, err := identitehttp.RequireSession(sessionAuthenticator, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer la protection du tableau de bord professeur: %w", err)
	}
	communicationRepository, err := communicationpostgres.NewRepository(dependances.BaseDeDonnees)
	if err != nil {
		return nil, fmt.Errorf("composer le repository communication: %w", err)
	}
	communicationModule, err := communication.New(communication.Dependencies{
		ClassAnnouncements: communicationRepository,
	})
	if err != nil {
		return nil, fmt.Errorf("composer le module communication: %w", err)
	}
	resolveStudentActor := func(r *http.Request) (communicationapplication.StudentActor, bool) {
		principal, ok := identitehttp.PrincipalFromContext(r.Context())
		if !ok {
			return communicationapplication.StudentActor{}, false
		}
		roles := principal.Roles()
		roleNames := make([]string, 0, len(roles))
		for _, role := range roles {
			roleNames = append(roleNames, role.String())
		}
		return communicationapplication.StudentActor{
			UserID: principal.UserID().String(),
			Roles:  roleNames,
		}, true
	}
	countUnreadClassAnnouncementsHandler, markClassAnnouncementReadHandler, err :=
		communicationhttp.NewStudentClassAnnouncementHandlers(
			communicationModule.CountStudentUnreadClassAnnouncements(),
			communicationModule.MarkStudentClassAnnouncementRead(),
			resolveStudentActor,
			dependances.Journal,
		)
	if err != nil {
		return nil, fmt.Errorf("composer les endpoints des annonces élève: %w", err)
	}
	familyRepository, err := famillepostgres.NewRepository(dependances.BaseDeDonnees)
	if err != nil {
		return nil, fmt.Errorf("composer le repository famille: %w", err)
	}
	familyModule, err := famille.New(famille.Dependencies{
		Consents: familyRepository,
		Clock:    horloge.Systeme{},
	})
	if err != nil {
		return nil, fmt.Errorf("composer le module famille: %w", err)
	}
	consentStatusHandler, createConsentHandler, publicConsentHandler, decideConsentHandler, err :=
		famillehttp.NewConsentHandlers(
			familyModule.Consents(),
			func(r *http.Request) (familleapplication.Actor, bool) {
				principal, ok := identitehttp.PrincipalFromContext(r.Context())
				if !ok {
					return familleapplication.Actor{}, false
				}
				roles := principal.Roles()
				roleNames := make([]string, 0, len(roles))
				for _, role := range roles {
					roleNames = append(roleNames, role.String())
				}
				return familleapplication.Actor{
					UserID: principal.UserID().String(),
					Roles:  roleNames,
				}, true
			},
			dependances.Journal,
		)
	if err != nil {
		return nil, fmt.Errorf("composer les handlers de consentement parental: %w", err)
	}
	consentRateLimiter, err := identitehttp.NewTeacherAccountRateLimiter(
		10,
		15*time.Minute,
		dependances.TrustProxyHeaders,
	)
	if err != nil {
		return nil, fmt.Errorf("composer la limitation des références parentales: %w", err)
	}
	reminderSync, err := identiteapplication.NewReminderSync(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la synchronisation des rappels: %w", err)
	}
	pushReminderSyncHandler, err := identitehttp.NewReminderSyncPushHandler(
		reminderSync,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'envoi des rappels hors ligne: %w", err)
	}
	pullReminderSyncHandler, err := identitehttp.NewReminderSyncPullHandler(
		reminderSync,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer la récupération des rappels synchronisés: %w", err)
	}
	teacherDashboard, err := identiteapplication.NewGetTeacherDashboard(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture du tableau de bord professeur: %w", err)
	}
	teacherDashboardHandler, err := identitehttp.NewTeacherDashboardHandler(
		teacherDashboard,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint du tableau de bord professeur: %w", err)
	}
	createTeacherClass, err := identiteapplication.NewCreateTeacherClass(repository, horloge.Systeme{})
	if err != nil {
		return nil, fmt.Errorf("composer la création de classe professeur: %w", err)
	}
	createTeacherClassHandler, err := identitehttp.NewTeacherClassCreationHandler(
		createTeacherClass,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de création de classe professeur: %w", err)
	}
	setTeacherClassAnnualHours, err := identiteapplication.NewSetTeacherClassAnnualHours(repository)
	if err != nil {
		return nil, fmt.Errorf("composer l'enregistrement des heures annuelles: %w", err)
	}
	setTeacherClassAnnualHoursHandler, err := identitehttp.NewTeacherClassAnnualHoursHandler(
		setTeacherClassAnnualHours,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint des heures annuelles: %w", err)
	}
	setTeacherClassSubjectAnnualHours, err := identiteapplication.NewSetTeacherClassSubjectAnnualHours(repository)
	if err != nil {
		return nil, fmt.Errorf("composer l'enregistrement des heures de matière: %w", err)
	}
	setTeacherClassSubjectAnnualHoursHandler, err := identitehttp.NewTeacherClassSubjectAnnualHoursHandler(
		setTeacherClassSubjectAnnualHours,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint des heures de matière: %w", err)
	}
	addTeacherSchool, err := identiteapplication.NewAddTeacherSchool(repository)
	if err != nil {
		return nil, fmt.Errorf("composer l'ajout d'établissement au professeur: %w", err)
	}
	addTeacherSchoolHandler, err := identitehttp.NewAddTeacherSchoolHandler(
		addTeacherSchool,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint d'ajout d'établissement: %w", err)
	}
	listTeacherSchools, err := identiteapplication.NewListTeacherSchools(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture des établissements du professeur: %w", err)
	}
	listTeacherSchoolsHandler, err := identitehttp.NewListTeacherSchoolsHandler(
		listTeacherSchools,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de lecture des établissements: %w", err)
	}
	teacherSchoolRateLimiter, err := identitehttp.NewTeacherAccountRateLimiter(
		5,
		15*time.Minute,
		dependances.TrustProxyHeaders,
	)
	if err != nil {
		return nil, fmt.Errorf("composer la limitation des codes d'établissement: %w", err)
	}
	listTeacherCourses, err := identiteapplication.NewListTeacherCourses(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture des cours professeur: %w", err)
	}
	listTeacherCoursesHandler, err := identitehttp.NewTeacherCoursesHandler(
		listTeacherCourses,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de lecture des cours professeur: %w", err)
	}
	listStudentCourses, err := identiteapplication.NewListStudentCourses(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture des cours élève: %w", err)
	}
	listStudentCoursesHandler, err := identitehttp.NewStudentCoursesHandler(
		listStudentCourses,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de lecture des cours élève: %w", err)
	}
	readStudentNotebook, err := identiteapplication.NewReadStudentNotebook(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture du cahier élève: %w", err)
	}
	readStudentNotebookHandler, err := identitehttp.NewStudentNotebookHandler(
		readStudentNotebook,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint du cahier élève: %w", err)
	}
	listStudentSchedule, err := identiteapplication.NewListStudentSchedule(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture de l'emploi du temps élève: %w", err)
	}
	listStudentScheduleHandler, err := identitehttp.NewStudentScheduleHandler(
		listStudentSchedule,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de l'emploi du temps élève: %w", err)
	}
	listStudentTodayLessons, err := identiteapplication.NewListStudentTodayLessons(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture des cours du jour élève: %w", err)
	}
	listStudentTodayLessonsHandler, err := identitehttp.NewStudentTodayLessonsHandler(
		listStudentTodayLessons,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint des cours du jour élève: %w", err)
	}
	listStudentAgenda, err := identiteapplication.NewListStudentAgenda(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture de l'agenda élève: %w", err)
	}
	listStudentAgendaHandler, err := identitehttp.NewStudentAgendaHandlerWithSchedule(
		listStudentAgenda,
		listStudentSchedule,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de l'agenda élève: %w", err)
	}
	studentFreeNotesService, err := identiteapplication.NewStudentFreeNotes(repository)
	if err != nil {
		return nil, fmt.Errorf("composer le service des notes libres de l'élève: %w", err)
	}
	listStudentFreeNotesHandler, createStudentFreeNoteHandler, updateStudentFreeNoteHandler,
		deleteStudentFreeNoteHandler, err := identitehttp.NewStudentFreeNotesHandler(
		studentFreeNotesService,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer les endpoints des notes libres de l'élève: %w", err)
	}
	saveTeacherClassSubjectNote, err := identiteapplication.NewSaveTeacherClassSubjectNote(repository)
	if err != nil {
		return nil, fmt.Errorf("composer l'enregistrement des notes de matière: %w", err)
	}
	saveTeacherClassSubjectNoteHandler, err := identitehttp.NewTeacherClassSubjectNoteHandler(
		saveTeacherClassSubjectNote,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint des notes de matière: %w", err)
	}
	listStudentSharedClassSubjectNotes, err := identiteapplication.NewListStudentSharedClassSubjectNotes(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture des notes de matière partagées: %w", err)
	}
	listStudentSharedClassSubjectNotesHandler, err := identitehttp.NewStudentSharedClassSubjectNotesHandler(
		listStudentSharedClassSubjectNotes,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint des notes de matière partagées: %w", err)
	}
	setStudentHomeworkStatus, err := identiteapplication.NewSetStudentHomeworkStatus(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la mise à jour des devoirs élève: %w", err)
	}
	setStudentHomeworkStatusHandler, err := identitehttp.NewStudentHomeworkStatusHandler(
		setStudentHomeworkStatus,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de mise à jour des devoirs élève: %w", err)
	}
	createTeacherHomework, err := identiteapplication.NewCreateTeacherHomework(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la création de devoir: %w", err)
	}
	createTeacherHomeworkHandler, err := identitehttp.NewTeacherHomeworkHandler(
		createTeacherHomework,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de création de devoir: %w", err)
	}
	createTeacherAssessment, err := identiteapplication.NewCreateTeacherAssessment(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la création de contrôle: %w", err)
	}
	createTeacherAssessmentHandler, err := identitehttp.NewTeacherAssessmentHandler(
		createTeacherAssessment,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de création de contrôle: %w", err)
	}
	createTeacherAnnouncement, err := identiteapplication.NewCreateTeacherAnnouncement(
		repository,
		dependances.AnnouncementRealtime,
	)
	if err != nil {
		return nil, fmt.Errorf("composer la création d'annonce: %w", err)
	}
	createTeacherAnnouncementHandler, err := identitehttp.NewTeacherAnnouncementHandler(
		createTeacherAnnouncement,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de création d'annonce: %w", err)
	}
	saveTeacherCourse, err := identiteapplication.NewSaveTeacherCourse(repository)
	if err != nil {
		return nil, fmt.Errorf("composer l'enregistrement des cours professeur: %w", err)
	}
	saveTeacherCourseHandler, err := identitehttp.NewTeacherCourseSaveHandler(
		saveTeacherCourse,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint d'enregistrement des cours professeur: %w", err)
	}
	sacService, err := identiteapplication.NewSacService(
		repository,
		repository,
		dependances.Stockage,
		dependances.StockageFichiersClasse,
		dependances.StockageBucket,
		dependances.StockageClasseBucket,
		dependances.StockageLienDuree,
		dependances.StockageTailleMax,
	)
	if err != nil {
		return nil, fmt.Errorf("composer le sac du professeur: %w", err)
	}
	studentChapterDocumentHandler, err := identitehttp.NewStudentChapterDocumentLinkHandler(
		sacService,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'accès aux documents de chapitre élève: %w", err)
	}
	studentClassDocumentsHandler, studentClassDocumentLinkHandler, err :=
		identitehttp.NewStudentClassDocumentsHandlers(sacService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'accès aux documents partagés de classe élève: %w", err)
	}
	classSacDocumentsService, err := identiteapplication.NewClassSacDocumentsService(repository)
	if err != nil {
		return nil, fmt.Errorf("composer les documents de classe: %w", err)
	}
	classSacDocumentsReadHandler, err := identitehttp.NewTeacherClassDocumentsReadHandler(
		classSacDocumentsService,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture des documents de classe: %w", err)
	}
	classSacDocumentsReplaceHandler, err := identitehttp.NewTeacherClassDocumentsReplaceHandler(
		classSacDocumentsService,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer la mise à jour des documents de classe: %w", err)
	}
	classSacSubjectDocumentsReplaceHandler, err := identitehttp.NewTeacherClassSubjectDocumentsReplaceHandler(
		classSacDocumentsService,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'association des documents aux matières: %w", err)
	}
	classDocumentSharingService, err := identiteapplication.NewTeacherClassDocumentSharingService(repository)
	if err != nil {
		return nil, fmt.Errorf("composer les préférences de partage des documents: %w", err)
	}
	classDocumentSharingHandler, err := identitehttp.NewTeacherClassDocumentSharingSettingsHandler(
		classDocumentSharingService,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint des préférences de partage: %w", err)
	}
	sacReadHandler, err := identitehttp.NewSacReadHandler(sacService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de lecture du sac: %w", err)
	}
	sacDocumentHandler, err := identitehttp.NewSacDocumentHandler(sacService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint d'ajout au sac: %w", err)
	}
	classSetupDocumentHandler, err := identitehttp.NewTeacherClassSetupDocumentHandler(
		sacService,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint d'ajout de fichiers de classe: %w", err)
	}
	sacDocumentTextHandler, err := identitehttp.NewSacDocumentTextHandler(sacService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de mise à jour du sac: %w", err)
	}
	sacDocumentDeleteHandler, err := identitehttp.NewSacDocumentDeleteHandler(sacService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de suppression du sac: %w", err)
	}
	sacDocumentLinkHandler, err := identitehttp.NewSacDocumentLinkHandler(sacService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de fichier du sac: %w", err)
	}
	sacSyncHandler, err := identitehttp.NewSacSyncHandler(sacService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de synchronisation du sac: %w", err)
	}
	sacPlaylistHandler, err := identitehttp.NewSacPlaylistHandler(sacService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de playlist du sac: %w", err)
	}
	sacPlaylistItemHandler, err := identitehttp.NewSacPlaylistItemHandler(sacService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de playlist du sac: %w", err)
	}
	sourceService, err := identiteapplication.NewCourseSourceService(
		repository,
		dependances.Stockage,
		dependances.ExtracteurDocuments,
		dependances.StockageLienDuree,
		dependances.SourceTailleMaxPDF,
		dependances.SourceTailleMaxImage,
		dependances.SourceImagesExtraites,
	)
	if err != nil {
		return nil, fmt.Errorf("composer les sources de cours: %w", err)
	}
	sourceCreateHandler, err := identitehttp.NewCourseSourceCreateHandler(sourceService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'import de source: %w", err)
	}
	sourceRetryHandler, err := identitehttp.NewCourseSourceRetryHandler(sourceService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer la relance d'extraction: %w", err)
	}
	sourceListHandler, err := identitehttp.NewCourseSourceListHandler(sourceService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer la liste des sources: %w", err)
	}
	sourceReadHandler, err := identitehttp.NewCourseSourceReadHandler(sourceService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture d'une source: %w", err)
	}
	sourceUpdateHandler, err := identitehttp.NewCourseSourceUpdateHandler(sourceService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer la mise à jour d'une source: %w", err)
	}
	sourceDeleteHandler, err := identitehttp.NewCourseSourceDeleteHandler(sourceService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer la suppression d'une source: %w", err)
	}
	sourceFileHandler, err := identitehttp.NewCourseSourceFileHandler(sourceService, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer le fichier d'une source: %w", err)
	}
	joinClass, err := identiteapplication.NewJoinClass(
		repository,
		dependances.Realtime,
	)
	if err != nil {
		return nil, fmt.Errorf("composer le rattachement à une classe: %w", err)
	}
	joinClassHandler, err := identitehttp.NewClassJoinHandlerWithSessions(
		joinClass,
		sessionAuthenticator,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de rattachement: %w", err)
	}
	readStudentFeedChanges, err := identiteapplication.NewReadStudentFeedChanges(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture du flux élève: %w", err)
	}
	readStudentFeedChangesHandler, err := identitehttp.NewStudentFeedChangesHandler(
		readStudentFeedChanges,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint du flux élève: %w", err)
	}
	listStudentClassMemberships, err := identiteapplication.NewListStudentClassMemberships(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture des adhésions élève: %w", err)
	}
	listStudentClassMembershipsHandler, err := identitehttp.NewStudentClassMembershipsHandler(
		listStudentClassMemberships,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint des adhésions élève: %w", err)
	}
	listJoinRequests, err := identiteapplication.NewListClassJoinRequests(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la lecture des demandes: %w", err)
	}
	listJoinRequestsHandler, err := identitehttp.NewClassJoinRequestsHandler(
		listJoinRequests,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint des demandes: %w", err)
	}
	decideJoinRequest, err := identiteapplication.NewDecideClassJoinRequest(
		repository,
		dependances.Realtime,
	)
	if err != nil {
		return nil, fmt.Errorf("composer la décision de rattachement: %w", err)
	}
	decideJoinRequestHandler, err := identitehttp.NewClassJoinDecisionHandler(
		decideJoinRequest,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de décision: %w", err)
	}
	classDetail, err := identiteapplication.NewGetTeacherClassDetail(repository)
	if err != nil {
		return nil, fmt.Errorf("composer le détail de classe: %w", err)
	}
	classDetailHandler, err := identitehttp.NewTeacherClassDetailHandler(
		classDetail,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint du détail de classe: %w", err)
	}
	saveClassSyllabus, err := identiteapplication.NewSaveTeacherClassSyllabus(repository)
	if err != nil {
		return nil, fmt.Errorf("composer l'enregistrement du syllabus: %w", err)
	}
	saveClassSyllabusHandler, err := identitehttp.NewTeacherClassSyllabusSaveHandler(
		saveClassSyllabus,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint d'enregistrement du syllabus: %w", err)
	}
	regenerateJoinCode, err := identiteapplication.NewRegenerateClassJoinCode(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la régénération du code de classe: %w", err)
	}
	regenerateJoinCodeHandler, err := identitehttp.NewTeacherClassJoinCodeHandler(
		regenerateJoinCode,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint du code de classe: %w", err)
	}
	listClassStudents, err := identiteapplication.NewListClassStudents(repository)
	if err != nil {
		return nil, fmt.Errorf("composer la liste des élèves: %w", err)
	}
	listClassStudentsHandler, err := identitehttp.NewClassStudentsHandler(
		listClassStudents,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint des élèves: %w", err)
	}
	teacherClassAttendance, err := identiteapplication.NewTeacherClassAttendance(repository)
	if err != nil {
		return nil, fmt.Errorf("composer les présences de classe: %w", err)
	}
	teacherClassAttendanceHandler, err := identitehttp.NewTeacherClassAttendanceHandler(
		teacherClassAttendance,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint des présences de classe: %w", err)
	}
	addClassSubject, err := identiteapplication.NewAddClassSubject(repository)
	if err != nil {
		return nil, fmt.Errorf("composer l'ajout de matière: %w", err)
	}
	addClassSubjectHandler, err := identitehttp.NewClassSubjectHandler(
		addClassSubject,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint d'ajout de matière: %w", err)
	}
	joinClassByCode, err := identiteapplication.NewJoinClassByCode(repository)
	if err != nil {
		return nil, fmt.Errorf("composer l'adhésion par code: %w", err)
	}
	joinClassByCodeHandler, err := identitehttp.NewClassJoinByCodeHandler(
		joinClassByCode,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint d'adhésion par code: %w", err)
	}
	otpSettings := dependances.OTPSettings
	if otpSettings.Length == 0 {
		otpSettings = identiteapplication.LoginCodeSettings{
			Length:      6,
			Lifetime:    5 * time.Minute,
			MaxAttempts: 5,
		}
	}
	var codeSender identiteapplication.LoginCodeSender
	if dependances.SMSProvider != nil {
		sender, err := identiteesmsafrica.NewLoginCodeSender(dependances.SMSProvider)
		if err != nil {
			return nil, fmt.Errorf("composer l'adaptateur SMS de connexion: %w", err)
		}
		codeSender = sender
	}
	requestLoginCode, err := identiteapplication.NewRequestLoginCode(
		repository,
		codeSender,
		horloge.Systeme{},
		otpSettings,
	)
	if err != nil {
		return nil, fmt.Errorf("composer la demande de code de connexion: %w", err)
	}
	loginCodeHandler, err := identitehttp.NewLoginCodeHandler(requestLoginCode, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de code de connexion: %w", err)
	}
	verifyLoginCode, err := identiteapplication.NewVerifyLoginCode(
		repository,
		horloge.Systeme{},
		otpSettings,
	)
	if err != nil {
		return nil, fmt.Errorf("composer la connexion: %w", err)
	}
	loginHandler, err := identitehttp.NewLoginHandler(verifyLoginCode, dependances.Journal)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de connexion: %w", err)
	}
	loginRateLimiter, err := identitehttp.NewTeacherAccountRateLimiter(
		10,
		15*time.Minute,
		dependances.TrustProxyHeaders,
	)
	if err != nil {
		return nil, fmt.Errorf("composer la limitation des codes de connexion: %w", err)
	}
	smsHealthHandler := identitehttp.NewSMSHealthHandler(
		dependances.SMSProvider != nil,
		dependances.SMSEnvironment,
	)
	verifyTeacherLoginCode, err := identiteapplication.NewVerifyTeacherLoginCode(
		repository,
		horloge.Systeme{},
	)
	if err != nil {
		return nil, fmt.Errorf("composer la connexion professeur par code: %w", err)
	}
	teacherCodeLoginHandler, err := identitehttp.NewTeacherCodeLoginHandler(
		verifyTeacherLoginCode,
		dependances.Journal,
	)
	if err != nil {
		return nil, fmt.Errorf("composer l'endpoint de connexion professeur: %w", err)
	}

	var (
		adminPage         http.Handler
		adminSchools      http.HandlerFunc
		adminTeachers     http.HandlerFunc
		adminTeacherCodes http.HandlerFunc
		adminLoginCodes   http.HandlerFunc
	)
	if dependances.Environnement == "development" {
		listAdminSchools, err := identiteapplication.NewListAdminSchools(repository)
		if err != nil {
			return nil, fmt.Errorf("composer la liste des établissements admin: %w", err)
		}
		adminSchools, err = identitehttp.NewAdminSchoolsHandler(listAdminSchools, dependances.Journal)
		if err != nil {
			return nil, fmt.Errorf("composer l'endpoint admin des établissements: %w", err)
		}
		listAdminTeachers, err := identiteapplication.NewListAdminTeachers(repository)
		if err != nil {
			return nil, fmt.Errorf("composer la liste des professeurs admin: %w", err)
		}
		adminTeachers, err = identitehttp.NewAdminTeachersHandler(listAdminTeachers, dependances.Journal)
		if err != nil {
			return nil, fmt.Errorf("composer l'endpoint admin des professeurs: %w", err)
		}
		generateRegistrationCode, err := identiteapplication.NewGenerateTeacherRegistrationCode(
			repository,
			repository,
			horloge.Systeme{},
		)
		if err != nil {
			return nil, fmt.Errorf("composer la génération des codes d'inscription: %w", err)
		}
		adminTeacherCodes, err = identitehttp.NewAdminTeacherRegistrationCodeHandler(
			generateRegistrationCode,
			dependances.Journal,
		)
		if err != nil {
			return nil, fmt.Errorf("composer l'endpoint admin des codes d'inscription: %w", err)
		}
		generateLoginCode, err := identiteapplication.NewGenerateTeacherLoginCode(
			repository,
			repository,
			horloge.Systeme{},
		)
		if err != nil {
			return nil, fmt.Errorf("composer la génération des codes de reconnexion: %w", err)
		}
		adminLoginCodes, err = identitehttp.NewAdminTeacherLoginCodeHandler(
			generateLoginCode,
			dependances.Journal,
		)
		if err != nil {
			return nil, fmt.Errorf("composer l'endpoint admin des codes de reconnexion: %w", err)
		}
		adminPage = adminui.Handler()
	}

	handler := serveur.NouveauRouteur(dependances.Journal, func(ctx context.Context) error {
		checkCtx, cancel := context.WithTimeout(ctx, dependances.DelaiVerificationBase)
		defer cancel()
		return dependances.BaseDeDonnees.Ping(checkCtx)
	}, serveur.AvecCORS(serveur.CORSConfig{
		AllowedOrigins:       dependances.OriginesCORS,
		AllowLocalhostOrigin: dependances.Environnement == "development",
	}), serveur.AvecDelaiRequete(dependances.DelaiRequete))
	handler.Post("/api/v1/accounts", createStudentAccountHandler)
	handler.Post("/api/v1/accounts/teachers", limitedTeacherAccountHandler.ServeHTTP)
	handler.Post(
		"/api/v1/sessions/code",
		loginRateLimiter.Middleware(http.HandlerFunc(loginCodeHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/auth/otp/send",
		loginRateLimiter.Middleware(http.HandlerFunc(loginCodeHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/sessions",
		loginRateLimiter.Middleware(http.HandlerFunc(loginHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/auth/otp/verify",
		loginRateLimiter.Middleware(http.HandlerFunc(loginHandler)).ServeHTTP,
	)
	handler.Get("/api/v1/sms/health", smsHealthHandler)
	handler.Post(
		"/api/v1/sessions/teacher",
		loginRateLimiter.Middleware(
			http.HandlerFunc(teacherCodeLoginHandler),
		).ServeHTTP,
	)
	handler.Post(
		"/api/v1/sync/push",
		requireSession(http.HandlerFunc(pushReminderSyncHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/sync/pull",
		requireSession(http.HandlerFunc(pullReminderSyncHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/dashboard",
		requireSession(http.HandlerFunc(teacherDashboardHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/classes",
		requireSession(http.HandlerFunc(createTeacherClassHandler)).ServeHTTP,
	)
	handler.Put(
		"/api/v1/teachers/classes/{classId}/hours",
		requireSession(http.HandlerFunc(setTeacherClassAnnualHoursHandler)).ServeHTTP,
	)
	handler.Put(
		"/api/v1/teachers/classes/{classId}/subjects/{subjectId}/hours",
		requireSession(http.HandlerFunc(setTeacherClassSubjectAnnualHoursHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/schools",
		requireSession(http.HandlerFunc(listTeacherSchoolsHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/schools",
		teacherSchoolRateLimiter.Middleware(
			requireSession(http.HandlerFunc(addTeacherSchoolHandler)),
		).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/courses",
		requireSession(http.HandlerFunc(listTeacherCoursesHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/courses",
		requireSession(http.HandlerFunc(listStudentCoursesHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/parental-consent",
		requireSession(consentStatusHandler).ServeHTTP,
	)
	handler.Post(
		"/api/v1/students/me/parental-consent",
		consentRateLimiter.MiddlewareWithErrorCode(
			requireSession(createConsentHandler),
			"consent_rate_limited",
		).ServeHTTP,
	)
	handler.Get(
		"/api/v1/parental-consents/{reference}",
		consentRateLimiter.MiddlewareWithErrorCode(publicConsentHandler, "consent_rate_limited").ServeHTTP,
	)
	handler.Post(
		"/api/v1/parental-consents/{reference}/decision",
		consentRateLimiter.MiddlewareWithErrorCode(
			requireSession(decideConsentHandler),
			"consent_rate_limited",
		).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/notebook",
		requireSession(http.HandlerFunc(readStudentNotebookHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/chapters/{chapterId}/documents/{documentId}",
		requireSession(studentChapterDocumentHandler).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/subjects/{subjectId}/class-documents",
		requireSession(studentClassDocumentsHandler).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/subjects/{subjectId}/class-documents/{documentId}",
		requireSession(studentClassDocumentLinkHandler).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/shared-class-notes",
		requireSession(listStudentSharedClassSubjectNotesHandler).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/schedule",
		requireSession(http.HandlerFunc(listStudentScheduleHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/today-lessons",
		requireSession(http.HandlerFunc(listStudentTodayLessonsHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/agenda",
		requireSession(http.HandlerFunc(listStudentAgendaHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/class-announcements/unread-count",
		requireSession(countUnreadClassAnnouncementsHandler).ServeHTTP,
	)
	handler.Post(
		"/api/v1/students/me/class-announcements/{announcementId}/read",
		requireSession(markClassAnnouncementReadHandler).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/notes",
		requireSession(http.HandlerFunc(listStudentFreeNotesHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/students/me/notes",
		requireSession(http.HandlerFunc(createStudentFreeNoteHandler)).ServeHTTP,
	)
	handler.Put(
		"/api/v1/students/me/notes/{noteId}",
		requireSession(http.HandlerFunc(updateStudentFreeNoteHandler)).ServeHTTP,
	)
	handler.Delete(
		"/api/v1/students/me/notes/{noteId}",
		requireSession(http.HandlerFunc(deleteStudentFreeNoteHandler)).ServeHTTP,
	)
	handler.Patch(
		"/api/v1/students/me/homework/{homeworkId}",
		requireSession(http.HandlerFunc(setStudentHomeworkStatusHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/classes/{classId}/subjects/{subjectId}/homework",
		requireSession(http.HandlerFunc(createTeacherHomeworkHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/classes/{classId}/subjects/{subjectId}/assessments",
		requireSession(http.HandlerFunc(createTeacherAssessmentHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/classes/{classId}/announcements",
		requireSession(http.HandlerFunc(createTeacherAnnouncementHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/classes/{classId}/documents",
		requireSession(http.HandlerFunc(classSacDocumentsReadHandler)).ServeHTTP,
	)
	handler.Put(
		"/api/v1/teachers/classes/{classId}/documents",
		requireSession(http.HandlerFunc(classSacDocumentsReplaceHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/classes/{classId}/documents/sharing-settings",
		requireSession(http.HandlerFunc(classDocumentSharingHandler)).ServeHTTP,
	)
	handler.Put(
		"/api/v1/teachers/classes/{classId}/documents/sharing-settings",
		requireSession(http.HandlerFunc(classDocumentSharingHandler)).ServeHTTP,
	)
	handler.Put(
		"/api/v1/teachers/classes/{classId}/subjects/{subjectId}/documents",
		requireSession(http.HandlerFunc(classSacSubjectDocumentsReplaceHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/classes/{classId}/documents/files",
		requireSession(http.HandlerFunc(classSetupDocumentHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/courses",
		requireSession(http.HandlerFunc(saveTeacherCourseHandler)).ServeHTTP,
	)
	handler.Put(
		"/api/v1/teachers/courses/{courseId}",
		requireSession(http.HandlerFunc(saveTeacherCourseHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/sac",
		requireSession(http.HandlerFunc(sacReadHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/sac/documents",
		requireSession(http.HandlerFunc(sacDocumentHandler)).ServeHTTP,
	)
	handler.Patch(
		"/api/v1/teachers/sac/documents/{documentId}",
		requireSession(http.HandlerFunc(sacDocumentTextHandler)).ServeHTTP,
	)
	handler.Delete(
		"/api/v1/teachers/sac/documents/{documentId}",
		requireSession(http.HandlerFunc(sacDocumentDeleteHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/sac/documents/{documentId}/link",
		requireSession(http.HandlerFunc(sacDocumentLinkHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/sac/sync",
		requireSession(http.HandlerFunc(sacSyncHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/sac/playlists",
		requireSession(http.HandlerFunc(sacPlaylistHandler)).ServeHTTP,
	)
	handler.Put(
		"/api/v1/teachers/sac/playlists/{playlistId}",
		requireSession(http.HandlerFunc(sacPlaylistItemHandler)).ServeHTTP,
	)
	handler.Delete(
		"/api/v1/teachers/sac/playlists/{playlistId}",
		requireSession(http.HandlerFunc(sacPlaylistItemHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/course-sources",
		requireSession(http.HandlerFunc(sourceCreateHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/course-sources",
		requireSession(http.HandlerFunc(sourceListHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/course-sources/{sourceId}",
		requireSession(http.HandlerFunc(sourceReadHandler)).ServeHTTP,
	)
	handler.Patch(
		"/api/v1/teachers/course-sources/{sourceId}",
		requireSession(http.HandlerFunc(sourceUpdateHandler)).ServeHTTP,
	)
	handler.Delete(
		"/api/v1/teachers/course-sources/{sourceId}",
		requireSession(http.HandlerFunc(sourceDeleteHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/course-sources/{sourceId}/file",
		requireSession(http.HandlerFunc(sourceFileHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/course-sources/{sourceId}/extract",
		requireSession(http.HandlerFunc(sourceRetryHandler)).ServeHTTP,
	)
	handler.Post("/api/v1/classes/join", joinClassHandler)
	handler.Get(
		"/api/v1/students/class-memberships",
		requireSession(http.HandlerFunc(listStudentClassMembershipsHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/students/me/changes",
		requireSession(http.HandlerFunc(readStudentFeedChangesHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/classes/{classId}",
		requireSession(http.HandlerFunc(classDetailHandler)).ServeHTTP,
	)
	handler.Put(
		"/api/v1/teachers/classes/{classId}/subjects/{subjectId}/syllabus",
		requireSession(http.HandlerFunc(saveClassSyllabusHandler)).ServeHTTP,
	)
	handler.Put(
		"/api/v1/teachers/classes/{classId}/subjects/{subjectId}/note",
		requireSession(saveTeacherClassSubjectNoteHandler).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/classes/{classId}/join-code",
		requireSession(http.HandlerFunc(regenerateJoinCodeHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/classes/{classId}/students",
		requireSession(http.HandlerFunc(listClassStudentsHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/classes/{classId}/attendance/{date}",
		requireSession(teacherClassAttendanceHandler).ServeHTTP,
	)
	handler.Put(
		"/api/v1/teachers/classes/{classId}/attendance/{date}",
		requireSession(teacherClassAttendanceHandler).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/classes/join",
		requireSession(http.HandlerFunc(joinClassByCodeHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/classes/{classId}/subjects",
		requireSession(http.HandlerFunc(addClassSubjectHandler)).ServeHTTP,
	)
	handler.Get(
		"/api/v1/teachers/classes/{classId}/join-requests",
		requireSession(http.HandlerFunc(listJoinRequestsHandler)).ServeHTTP,
	)
	handler.Post(
		"/api/v1/teachers/classes/{classId}/join-requests/{studentId}/decision",
		requireSession(http.HandlerFunc(decideJoinRequestHandler)).ServeHTTP,
	)
	if adminPage != nil {
		handler.Get("/admin", adminPage.ServeHTTP)
		handler.Get("/api/v1/admin/schools", adminSchools)
		handler.Get("/api/v1/admin/teachers", adminTeachers)
		handler.Post("/api/v1/admin/teacher-codes", adminTeacherCodes)
		handler.Post("/api/v1/admin/teacher-login-codes", adminLoginCodes)
		dependances.Journal.Warn(
			"interface d'administration montée sans authentification",
			"page", "/admin",
			"environnement", dependances.Environnement,
		)
	}
	return handler, nil
}

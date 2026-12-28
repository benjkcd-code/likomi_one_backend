package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/amarie/likomi-one-backend/internal/application"
	identiteapplication "github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	"github.com/amarie/likomi-one-backend/internal/modules/identite/infrastructure/mistral"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees"
	"github.com/amarie/likomi-one-backend/internal/plateforme/configuration"
	"github.com/amarie/likomi-one-backend/internal/plateforme/journalisation"
	realtimeplatform "github.com/amarie/likomi-one-backend/internal/plateforme/realtime"
	"github.com/amarie/likomi-one-backend/internal/plateforme/sms"
	esmsafrica "github.com/amarie/likomi-one-backend/internal/plateforme/sms/esmsafrica"
	"github.com/amarie/likomi-one-backend/internal/plateforme/stockage"
)

func run() error {
	envFile := flag.String("env-file", ".env", "fichier .env chargé au démarrage (vide pour l'ignorer)")
	flag.Parse()
	if *envFile != "" {
		ajoutees, err := configuration.ChargerVariables(*envFile)
		if err != nil {
			return fmt.Errorf("charger %s: %w", *envFile, err)
		}
		if ajoutees > 0 {
			slog.Info("variables chargées depuis le fichier d'environnement",
				"fichier", *envFile, "variables", ajoutees)
		}
	}

	cfg, err := configuration.Charger()
	if err != nil {
		return fmt.Errorf("charger la configuration: %w", err)
	}

	logger := journalisation.Nouveau(cfg.LogLevel, cfg.Environment).With("app", cfg.AppName)
	var smsProvider sms.Provider
	if cfg.ESMSToken != "" {
		smsProvider, err = esmsafrica.New(esmsafrica.Configuration{
			APIURL:      cfg.ESMSAPIURL,
			Token:       cfg.ESMSToken,
			Environment: cfg.ESMSEnvironment,
			SenderID:    cfg.ESMSSenderID,
		})
		if err != nil {
			return fmt.Errorf("configurer le fournisseur eSMS Africa: %w", err)
		}
		logger.Info("fournisseur SMS configuré", "provider", "esmsafrica", "environment", cfg.ESMSEnvironment)
	} else {
		logger.Warn("ESMS_TOKEN absent: l'envoi OTP répond 503")
	}
	pool, err := base_de_donnees.NouveauPool(context.Background(), cfg)
	if err != nil {
		return fmt.Errorf("initialiser le pool PostgreSQL: %w", err)
	}
	defer pool.Close()

	var magasin stockage.Stockage
	var stockageFichiersClasse stockage.Stockage
	if cfg.StockageActif() {
		supabase, err := stockage.NewSupabase(cfg.StorageURL, cfg.StorageBucket, cfg.StorageKey)
		if err != nil {
			return fmt.Errorf("initialiser le stockage Supabase: %w", err)
		}
		magasin = supabase
		logger.Info("stockage Supabase configuré", "bucket", cfg.StorageBucket)
		supabaseClasse, err := stockage.NewSupabase(
			cfg.StorageURL,
			cfg.StorageClassFilesBucket,
			cfg.StorageKey,
		)
		if err != nil {
			return fmt.Errorf("initialiser le stockage des fichiers de classe: %w", err)
		}
		stockageFichiersClasse = supabaseClasse
		logger.Info("stockage des fichiers de classe configuré", "bucket", cfg.StorageClassFilesBucket)
	} else {
		logger.Warn("stockage Supabase non configuré: l'envoi de fichiers du sac est désactivé")
	}

	var extracteur identiteapplication.ExtracteurDocuments
	var realtime identiteapplication.ClassJoinRealtimeBroadcaster
	var announcementRealtime identiteapplication.TeacherAnnouncementRealtimeBroadcaster
	if cfg.RealtimeActif() {
		broadcaster, broadcasterErr := realtimeplatform.NewSupabaseBroadcaster(
			cfg.StorageURL,
			cfg.RealtimeKey,
		)
		if broadcasterErr != nil {
			return fmt.Errorf("initialiser Supabase Realtime: %w", broadcasterErr)
		}
		realtime = broadcaster
		announcementRealtime = broadcaster
		logger.Info("Supabase Realtime configuré")
	}
	if cfg.ExtractionActive() {
		adaptateur, err := mistral.NewOcr(
			cfg.MistralAPIKey,
			cfg.MistralOCRModel,
			cfg.MistralOCRBaseURL,
			cfg.MistralOCRTimeout,
			cfg.MistralOCRImages,
		)
		if err != nil {
			return fmt.Errorf("initialiser l'extraction Mistral OCR: %w", err)
		}

		extracteur = adaptateur
		logger.Info("extraction Mistral OCR configurée", "modele", cfg.MistralOCRModel)
	} else {
		logger.Warn("MISTRAL_API_KEY absente: l'import OCR répond 503")
	}

	handler, err := application.NouveauRouteurAPI(application.Dependances{
		BaseDeDonnees:          pool,
		Journal:                logger,
		DelaiVerificationBase:  cfg.DatabaseHealthTimeout,
		DelaiRequete:           cfg.HTTPRequestTimeout,
		Environnement:          cfg.Environment,
		OriginesCORS:           cfg.CORSAllowedOrigins,
		TrustProxyHeaders:      cfg.TrustProxyHeaders,
		Stockage:               magasin,
		StockageFichiersClasse: stockageFichiersClasse,
		StockageBucket:         cfg.StorageBucket,
		StockageClasseBucket:   cfg.StorageClassFilesBucket,
		StockageLienDuree:      cfg.StorageSignedURLTTL,
		StockageTailleMax:      cfg.StorageMaxUpload,
		Realtime:               realtime,
		AnnouncementRealtime:   announcementRealtime,
		ExtracteurDocuments:    extracteur,
		SourceTailleMaxPDF:     cfg.MistralOCRMaxPDF,
		SourceTailleMaxImage:   cfg.MistralOCRMaxImage,
		SourceImagesExtraites:  cfg.MistralOCRImages,
		SMSProvider:            smsProvider,
		SMSEnvironment:         cfg.ESMSEnvironment,
		OTPSettings: identiteapplication.LoginCodeSettings{
			Length:      cfg.OTPLength,
			Lifetime:    cfg.OTPExpiration,
			MaxAttempts: cfg.OTPMaxAttempts,
			HashSecret:  cfg.OTPHashSecret,
		},
	})
	if err != nil {
		return fmt.Errorf("composer les routes API: %w", err)
	}
	handler = otelhttp.NewHandler(handler, "likomi-one-api")

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddress(),
		Handler:           handler,
		ReadTimeout:       cfg.HTTPReadTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("serveur API démarré", "address", httpServer.Addr, "environment", cfg.Environment)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("écouter les requêtes HTTP: %w", err)
			return
		}
		serverErrors <- nil
	}()

	select {
	case err := <-serverErrors:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTPShutdownTimeout)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		if closeErr := httpServer.Close(); closeErr != nil {
			return errors.Join(fmt.Errorf("arrêter proprement le serveur: %w", err), closeErr)
		}
		return fmt.Errorf("arrêter proprement le serveur: %w", err)
	}

	logger.Info("serveur API arrêté")
	return <-serverErrors
}

func main() {
	if err := run(); err != nil {
		slog.Error("arrêt de l'API", "error", err)
		os.Exit(1)
	}
}

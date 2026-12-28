package application

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	identiteapplication "github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	"github.com/amarie/likomi-one-backend/internal/plateforme/sms"
	"github.com/amarie/likomi-one-backend/internal/plateforme/stockage"
)

// Dependances regroupe les adaptateurs partagés injectés à la composition.
type Dependances struct {
	BaseDeDonnees         *pgxpool.Pool
	Journal               *slog.Logger
	DelaiVerificationBase time.Duration
	DelaiRequete          time.Duration
	Environnement         string
	OriginesCORS          []string
	TrustProxyHeaders     bool

	// Stockage reste nil quand Supabase Storage n'est pas configuré : les
	// documents texte du sac fonctionnent, l'envoi de fichiers répond 503.
	Stockage               stockage.Stockage
	StockageFichiersClasse stockage.Stockage
	StockageBucket         string
	StockageClasseBucket   string
	StockageLienDuree      time.Duration
	StockageTailleMax      int64
	Realtime               identiteapplication.ClassJoinRealtimeBroadcaster
	AnnouncementRealtime   identiteapplication.TeacherAnnouncementRealtimeBroadcaster

	// ExtracteurDocuments reste nil quand MISTRAL_API_KEY est absente : les
	// routes d'import répondent 503 sans empêcher l'API de démarrer.
	ExtracteurDocuments   identiteapplication.ExtracteurDocuments
	SourceTailleMaxPDF    int64
	SourceTailleMaxImage  int64
	SourceImagesExtraites bool

	SMSProvider    sms.Provider
	SMSEnvironment string
	OTPSettings    identiteapplication.LoginCodeSettings
}

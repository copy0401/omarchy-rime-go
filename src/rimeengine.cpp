#include "rimeengine.h"

#include <QCoreApplication>
#include <QDir>
#include <QFileInfo>
#include <QStandardPaths>

namespace {
QString engineText(const char *text) {
    return QCoreApplication::translate("RimeEngine", text);
}
}

RimeEngine::RimeEngine() : m_api(rime_get_api()) {
    if (m_api && m_api->get_version)
        m_version = QString::fromUtf8(m_api->get_version());

    m_userDir = QDir::homePath() + "/.local/share/omarchy-rime-go/rime";

    // Rime's shared data ships with the distribution; accept an override for
    // development builds that stage their own schemas.
    m_sharedDir = qEnvironmentVariable("RIME_SHARED_DATA_DIR", "/usr/share/rime-data");
    if (!QFileInfo::exists(m_sharedDir + "/default.yaml")) {
        const QString local = "/usr/local/share/rime-data";
        if (QFileInfo::exists(local + "/default.yaml"))
            m_sharedDir = local;
    }
}

RimeEngine::~RimeEngine() {
    finalize();
}

bool RimeEngine::initialize(QString *error) {
    if (ready())
        return true;
    if (!m_api) {
        if (error) *error = engineText("librime is not available");
        return false;
    }
    if (!QFileInfo::exists(m_sharedDir + "/default.yaml")) {
        if (error) *error = engineText("Rime shared data not found at %1").arg(m_sharedDir);
        return false;
    }
    if (!QDir().mkpath(m_userDir)) {
        if (error) *error = engineText("Cannot create %1").arg(m_userDir);
        return false;
    }

    RimeTraits traits = {0};
    RIME_STRUCT_INIT(RimeTraits, traits);
    const QByteArray shared = m_sharedDir.toUtf8();
    const QByteArray user = m_userDir.toUtf8();
    const QByteArray app = QByteArrayLiteral("rime.omarchy-rime-go");
    traits.shared_data_dir = shared.constData();
    traits.user_data_dir = user.constData();
    traits.distribution_name = "omarchy-rime-go";
    traits.distribution_code_name = "omarchy-rime-go";
    traits.distribution_version = "0.1.0";
    traits.app_name = app.constData();

    m_api->setup(&traits);
    m_api->initialize(&traits);
    m_initialized = true;

    // The first launch has no user build directory yet, so it needs a full
    // check; later launches only refresh what changed.
    const bool firstRun = !QFileInfo::exists(m_userDir + "/build");
    m_api->start_maintenance(firstRun ? True : False);
    m_api->join_maintenance_thread();

    m_session = m_api->create_session();
    if (!m_session) {
        if (error) *error = engineText("Could not create a Rime session");
        finalize();
        return false;
    }

    reloadSchemas();
    return true;
}

void RimeEngine::finalize() {
    if (!m_api || !m_initialized)
        return;
    if (m_session) {
        m_api->destroy_session(m_session);
        m_session = 0;
    }
    m_api->finalize();
    m_initialized = false;
}

bool RimeEngine::reloadSchemas() {
    m_schemas.clear();
    if (!m_api || !ready())
        return false;
    RimeSchemaList list = {0};
    if (!m_api->get_schema_list(&list))
        return false;
    for (size_t i = 0; i < list.size; ++i) {
        QVariantMap item;
        item.insert("id", QString::fromUtf8(list.list[i].schema_id ? list.list[i].schema_id : ""));
        item.insert("name", QString::fromUtf8(list.list[i].name ? list.list[i].name : ""));
        m_schemas.append(item);
    }
    m_api->free_schema_list(&list);
    return !m_schemas.isEmpty();
}

bool RimeEngine::selectSchema(const QString &id) {
    if (!ready())
        return false;
    return m_api->select_schema(m_session, id.toUtf8().constData());
}

RimeEngine::Snapshot RimeEngine::snapshot() const {
    Snapshot result;
    if (!ready())
        return result;

    RimeStatus status = {0};
    RIME_STRUCT_INIT(RimeStatus, status);
    if (m_api->get_status(m_session, &status)) {
        result.asciiMode = status.is_ascii_mode;
        result.fullShape = status.is_full_shape;
        result.simplified = status.is_simplified;
        result.schemaId = QString::fromUtf8(status.schema_id ? status.schema_id : "");
        result.schemaName = QString::fromUtf8(status.schema_name ? status.schema_name : "");
        m_api->free_status(&status);
    }

    RimeContext context = {0};
    RIME_STRUCT_INIT(RimeContext, context);
    if (m_api->get_context(m_session, &context)) {
        result.preedit = QString::fromUtf8(context.composition.preedit ? context.composition.preedit : "");
        result.caretPos = context.composition.cursor_pos;
        result.composing = !result.preedit.isEmpty();
        result.highlighted = context.menu.highlighted_candidate_index;
        result.pageSize = context.menu.page_size;
        result.pageNo = context.menu.page_no;
        result.isLastPage = context.menu.is_last_page;
        result.totalCandidates = totalCandidates(context, result.preedit);
        for (int i = 0; i < context.menu.num_candidates; ++i) {
            const auto &candidate = context.menu.candidates[i];
            Candidate item;
            item.text = QString::fromUtf8(candidate.text ? candidate.text : "");
            item.comment = QString::fromUtf8(candidate.comment ? candidate.comment : "");
            item.label = context.select_labels && context.select_labels[i]
                       ? QString::fromUtf8(context.select_labels[i])
                       : QString::number(i + 1);
            result.candidates.append(item);
            result.selectLabels.append(item.label);
        }
        m_api->free_context(&context);
    } else {
        // No menu: the composition ended, the cached total must not be
        // reused for the next one.
        m_totalCandidates = 0;
        m_totalForPreedit.clear();
    }

    return result;
}

// Rime's menu.num_candidates only holds the candidates of the *current* page
// (it never exceeds menu/page_size), so it cannot be used to compute the
// number of pages.  Two sources give the real total:
//
//   - on the last page every earlier page was full, so the page number and
//     the number of candidates on that page add up to the total;
//   - otherwise the whole candidate list is walked with the candidate list
//     iterator (this is what fcitx5-rime does as well).
//
// The walk is cached: the candidate list only changes with the composition.
int RimeEngine::totalCandidates(const RimeContext &context, const QString &preedit) const {
    const int pageSize = context.menu.page_size;
    const int pageNo = context.menu.page_no;
    const int pageCands = context.menu.num_candidates;

    if (context.menu.is_last_page && pageSize > 0) {
        const int total = pageNo * pageSize + pageCands;
        m_totalCandidates = total;
        m_totalForPreedit = preedit;
        return total;
    }

    if (m_totalCandidates > 0 && m_totalForPreedit == preedit)
        return m_totalCandidates;

    int total = 0;
    RimeCandidateListIterator iter = {0};
    if (m_api->candidate_list_begin(m_session, &iter)) {
        while (m_api->candidate_list_next(&iter))
            ++total;
        m_api->candidate_list_end(&iter);
    }
    m_totalCandidates = total;
    m_totalForPreedit = preedit;
    return total;
}

bool RimeEngine::processKey(int keysym, int mask) {
    if (!ready())
        return false;
    return m_api->process_key(m_session, keysym, mask);
}

QString RimeEngine::takeCommit() {
    if (!ready())
        return {};
    RimeCommit commit = {0};
    RIME_STRUCT_INIT(RimeCommit, commit);
    QString text;
    if (m_api->get_commit(m_session, &commit)) {
        text = QString::fromUtf8(commit.text ? commit.text : "");
        m_api->free_commit(&commit);
    }
    return text;
}

void RimeEngine::clearComposition() {
    if (ready())
        m_api->clear_composition(m_session);
}

bool RimeEngine::selectCandidate(int index) {
    if (!ready())
        return false;
    if (RIME_API_AVAILABLE(m_api, select_candidate_on_current_page))
        return m_api->select_candidate_on_current_page(m_session, static_cast<size_t>(index));
    return m_api->select_candidate(m_session, static_cast<size_t>(index));
}

bool RimeEngine::changePage(bool backward) {
    if (!ready())
        return false;
    if (RIME_API_AVAILABLE(m_api, change_page))
        return m_api->change_page(m_session, backward ? True : False);
    return m_api->process_key(m_session, backward ? 0xFF55 : 0xFF56, 0);
}

void RimeEngine::setOption(const QString &name, bool value) {
    if (ready())
        m_api->set_option(m_session, name.toUtf8().constData(), value ? True : False);
}

bool RimeEngine::option(const QString &name) const {
    return ready() && m_api->get_option(m_session, name.toUtf8().constData());
}

bool RimeEngine::deploy() {
    if (!m_api || !m_initialized)
        return false;
    m_api->start_maintenance(True);
    m_api->join_maintenance_thread();
    return reloadSchemas();
}

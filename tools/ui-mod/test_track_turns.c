// The two jobs that write a song's row in Engine's library take turns: track_turns.h and install_track_turns.
// Native (AArch64) and armhf, from the repository root:
//   gcc -std=gnu11 -O2 -Wall -Wextra -Werror tools/ui-mod/test_track_turns.c -ldl -lpthread -lm -o out/test_track_turns
//   arm-linux-gnueabihf-gcc -std=gnu11 -O2 -Wall -Wextra -Werror tools/ui-mod/test_track_turns.c -ldl -lpthread -lm -o out/test_track_turns32
#define ENGINE_UI_HOOK_TEST
#define SC_TURN_LIMIT_NS 300000000ull // 0.3 s in here
int hook_test_engine = 1;
#include "engine_ui_hook.c"
#include <assert.h>

// ---- Engine's side: a library with one song, and the two jobs as Engine has them -------------------------------------------

struct row {
    double bpm;
    int analysed, key;
};
static struct row library;
static pthread_mutex_t db = PTHREAD_MUTEX_INITIALIZER; // SQLite: one statement at a time, not one job at a time

static struct row row_read(void) {
    pthread_mutex_lock(&db);
    struct row r = library;
    pthread_mutex_unlock(&db);
    return r;
}

static void row_write(struct row r) {
    pthread_mutex_lock(&db);
    library = r;
    pthread_mutex_unlock(&db);
}

static void ms(int n) { nanosleep(&(struct timespec){n / 1000, n % 1000 * 1000000L}, NULL); }

static int bpm_has_read, save_started, save_done, other_ran;

// UpdateTrackBPMJob: reads the row, puts the deck's tempo in, writes all of it back.
static void engine_bpm_job(void *job) {
    (void)job;
    struct row r = row_read();
    __atomic_store_n(&bpm_has_read, 1, __ATOMIC_RELEASE);
    for (int i = 0; i < 30 && !__atomic_load_n(&save_done, __ATOMIC_ACQUIRE); i++) ms(1); // a slow stick
    r.bpm = 128;
    row_write(r);
}

// A Task keeps the function it is made of in the object; Engine's run of every Task calls that.
struct task {
    unsigned char before[128];
    void (*function)(void);
};

static void saving_track(void) {
    __atomic_store_n(&save_started, 1, __ATOMIC_RELEASE);
    row_write((struct row){.bpm = 128, .analysed = 1, .key = 7});
    __atomic_store_n(&save_done, 1, __ATOMIC_RELEASE);
}

static void loading_artwork(void) { __atomic_store_n(&other_ran, 1, __ATOMIC_RELEASE); }

static void engine_task(void *job) { ((struct task *)job)->function(); }

// ---- its two tables, on pages of their own --------------------------------------------------------------------------------

static union {
    uintptr_t slot[8];
    char pages[2][65536];
} tables __attribute__((aligned(65536)));
#define BPM_SLOT 3
#define TASK_SLOT (65536 / sizeof(uintptr_t) + 5)

extern const char __executable_start[];
static struct engine_build fake;
static size_t page;

static uint32_t at(const void *p) { return (uint32_t)((uintptr_t)p - (uintptr_t)__executable_start); }

static void stock_tables(void) {
    assert(!mprotect(&tables, sizeof tables, PROT_READ | PROT_WRITE));
    ((uintptr_t *)&tables)[BPM_SLOT] = (uintptr_t)engine_bpm_job;
    ((uintptr_t *)&tables)[TASK_SLOT] = (uintptr_t)engine_task;
    fake = (struct engine_build){.name = "test",
                                 .tt_bpm_slot = at((uintptr_t *)&tables + BPM_SLOT), .tt_bpm_fn = at((void *)engine_bpm_job),
                                 .tt_task_slot = at((uintptr_t *)&tables + TASK_SLOT), .tt_task_fn = at((void *)engine_task),
                                 .tt_save = {at((void *)saving_track)}, .tt_invoker = offsetof(struct task, function)};
    build = &fake;
}

static int bpm_replaced(void) { return ((uintptr_t *)&tables)[BPM_SLOT] != (uintptr_t)engine_bpm_job; }
static int task_replaced(void) { return ((uintptr_t *)&tables)[TASK_SLOT] != (uintptr_t)engine_task; }

// Engine starts a job through the table of its class.
static void *run_bpm(void *unused) {
    ((void (*)(void *))((uintptr_t *)&tables)[BPM_SLOT])(NULL);
    return unused;
}
static void *run_task(void *function) {
    struct task t = {.function = (void (*)(void))function};
    ((void (*)(void *))((uintptr_t *)&tables)[TASK_SLOT])(&t);
    return NULL;
}

// The two jobs of one analysed song, the save as soon as the other job has read the row. Returns the row they leave.
static struct row analysed_song(int save_first) {
    row_write((struct row){.bpm = 0, .analysed = 0, .key = -1});
    bpm_has_read = save_started = save_done = 0;
    pthread_t bpm, save;
    if (save_first) {
        assert(!pthread_create(&save, NULL, run_task, (void *)saving_track));
        assert(!pthread_create(&bpm, NULL, run_bpm, NULL));
    } else {
        assert(!pthread_create(&bpm, NULL, run_bpm, NULL));
        while (!__atomic_load_n(&bpm_has_read, __ATOMIC_ACQUIRE)) ms(1);
        assert(!pthread_create(&save, NULL, run_task, (void *)saving_track));
    }
    pthread_join(bpm, NULL);
    pthread_join(save, NULL);
    return row_read();
}

static void write_file(const char *path, const char *text) {
    FILE *f = fopen(path, "w");
    assert(f && fputs(text, f) >= 0 && !fclose(f));
}

int main(void) {
    const uintptr_t base = (uintptr_t)__executable_start;
    page = (size_t)sysconf(_SC_PAGESIZE);
    char conf[] = "/tmp/track-turns-XXXXXX";
    assert(mkstemp(conf) >= 0);
    hf_path = conf;
    hf_reload();

    // Engine alone: the save falls between the other job's reading and its writing, and the analysis is gone.
    stock_tables();
    struct row left = analysed_song(0);
    assert(left.bpm == 128 && !left.analysed && left.key == -1);

    // An Engine without verified places, one with something else in either place, and the switched-off feature: nothing is changed.
    fake.tt_bpm_slot = 0;
    install_track_turns(base, page);
    assert(!bpm_replaced() && !task_replaced());
    stock_tables();
    fake.tt_task_fn += 8;
    install_track_turns(base, page);
    assert(!bpm_replaced() && !task_replaced());
    stock_tables();
    fake.tt_bpm_fn += 8;
    install_track_turns(base, page);
    assert(!bpm_replaced() && !task_replaced());
    stock_tables();
    write_file(conf, "sqlite-tuning\n");
    hf_reload();
    install_track_turns(base, page);
    assert(!bpm_replaced() && !task_replaced());
    write_file(conf, "");
    hf_reload();

    // In turns: the same song keeps its analysis, whichever job comes first.
    stock_tables();
    install_track_turns(base, page);
    assert(bpm_replaced() && task_replaced());
    for (int i = 0; i < 20; i++) {
        left = analysed_song(i & 1);
        assert(left.bpm == 128 && left.analysed && left.key == 7);
        assert(!tt_turn);
    }

    // Any other job never waits, not even while somebody is at the library.
    pthread_t thread;
    const uint64_t mine = sc_turn_take(&tt_turn);
    assert(tt_turn == mine);
    run_task((void *)loading_artwork);
    assert(other_ran && tt_turn == mine);

    // One job is stuck at its drive and quick loads bring more and more of them: three wait, and the next ones go on at once, so Engine's
    // eight threads never all wait here and a load finds one.
    pthread_t crowd[SC_TURN_WAITING];
    for (int i = 0; i < SC_TURN_WAITING; i++) assert(!pthread_create(&crowd[i], NULL, run_bpm, NULL));
    while (__atomic_load_n(&tt_waiting, __ATOMIC_ACQUIRE) < SC_TURN_WAITING) ms(1);
    save_done = 0;
    const uint64_t came = sc_turn_now();
    run_task((void *)saving_track);
    assert(save_done && sc_turn_now() - came < 50000000u && tt_waiting == SC_TURN_WAITING);
    for (int i = 0; i < SC_TURN_WAITING; i++) pthread_join(crowd[i], NULL);
    assert(!tt_waiting && !tt_turn);

    // A job that never gives its turn back (an exception went through) holds up the next one for the limit, no longer, and only that one.
    save_done = 0;
    const uint64_t again = sc_turn_take(&tt_turn);
    const uint64_t start = sc_turn_now();
    assert(!pthread_create(&thread, NULL, run_task, (void *)saving_track));
    ms(100);
    assert(!__atomic_load_n(&save_done, __ATOMIC_ACQUIRE));
    pthread_join(thread, NULL);
    const uint64_t waited = sc_turn_now() - start;
    assert(save_done && waited > 150000000u && waited < 3000000000u);
    assert(!tt_turn);
    // Its late give frees nobody else's turn.
    const uint64_t next = sc_turn_take(&tt_turn);
    sc_turn_give(&tt_turn, mine);
    sc_turn_give(&tt_turn, again);
    assert(tt_turn == next);
    sc_turn_give(&tt_turn, next);
    assert(!tt_turn);

    unlink(conf);
    puts("the jobs that write a song's row take turns: PASS");
}

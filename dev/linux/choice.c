/*
 * Minimal replacement for Windows' choice.exe, which Wine does not ship.
 * Only used for running ytBATCH under Wine during development.
 *
 * Supported: /C choices, /N, /CS, /M text, /T seconds together with /D choice.
 * Exit code: 1-based index of the chosen key, 255 on error or end of input.
 */
#include <conio.h>
#include <ctype.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <windows.h>

static int eq(const char *a, const char *b) { return _stricmp(a, b) == 0; }

static int find_key(const char *choices, int key, int case_sensitive)
{
    for (int i = 0; choices[i]; i++) {
        if (case_sensitive ? choices[i] == key
                           : toupper((unsigned char)choices[i]) == toupper(key))
            return i + 1;
    }
    return 0;
}

int main(int argc, char **argv)
{
    const char *choices = "YN";
    const char *message = NULL;
    int hide_prompt = 0, case_sensitive = 0, timeout = -1, def = 0;

    for (int i = 1; i < argc; i++) {
        const char *a = argv[i];
        if (eq(a, "/N")) hide_prompt = 1;
        else if (eq(a, "/CS")) case_sensitive = 1;
        else if (eq(a, "/C") && i + 1 < argc) choices = argv[++i];
        else if (eq(a, "/M") && i + 1 < argc) message = argv[++i];
        else if (eq(a, "/T") && i + 1 < argc) timeout = atoi(argv[++i]);
        else if (eq(a, "/D") && i + 1 < argc) def = argv[++i][0];
        else if (_strnicmp(a, "/C:", 3) == 0) choices = a + 3;
        else if (_strnicmp(a, "/T:", 3) == 0) timeout = atoi(a + 3);
        else if (_strnicmp(a, "/D:", 3) == 0) def = a[3];
        else {
            fprintf(stderr, "choice: unsupported argument '%s'\n", a);
            return 255;
        }
    }
    if (!choices[0] || (timeout >= 0 && !find_key(choices, def, case_sensitive))) {
        fprintf(stderr, "choice: invalid /C, /T or /D\n");
        return 255;
    }

    if (message) printf("%s", message);
    if (!hide_prompt) {
        printf("%s[", message ? " " : "");
        for (int i = 0; choices[i]; i++) printf(i ? ",%c" : "%c", choices[i]);
        printf("]?");
    }
    fflush(stdout);

    DWORD deadline = timeout >= 0 ? GetTickCount() + (DWORD)timeout * 1000 : 0;
    for (;;) {
        int key;
        if (timeout >= 0) {
            while (!_kbhit()) {
                if ((LONG)(GetTickCount() - deadline) >= 0) {
                    key = def;
                    goto chosen;
                }
                Sleep(50);
            }
        }
        key = _getch();
        if (key == EOF || key == 3) return 255; /* end of input or Ctrl+C */
        if (key == 0 || key == 0xE0) { _getch(); continue; } /* arrow/function keys */
    chosen:;
        int idx = find_key(choices, key, case_sensitive);
        if (idx) {
            printf("%c\n", choices[idx - 1]);
            fflush(stdout);
            return idx;
        }
        Beep(750, 100);
    }
}

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

typedef struct {
    void *bytes;
    size_t length;
} broker_buffer;

int32_t broker_context(bool presence, const void *password, size_t length, void **out);
void broker_context_invalidate(void *auth);
void broker_context_close(void *auth);
int32_t broker_item_read(void *auth, const char *service, const char *account, broker_buffer *out);
int32_t broker_item_add(void *auth, const char *service, const char *account, const void *value, size_t length);
int32_t broker_item_update(void *auth, const char *service, const char *account, const void *value, size_t length);
int32_t broker_item_delete(const char *service, const char *account);
int32_t broker_item_list(void *auth, const char *service, broker_buffer *out);
bool broker_in_user_session(void);
void broker_buffer_free(broker_buffer buffer);

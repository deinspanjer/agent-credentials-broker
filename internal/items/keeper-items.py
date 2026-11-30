"""List and save Keeper records for the broker's configuration app.

The app runs this file with the Python interpreter of the installed Keeper
Commander, as `PYTHON -I keeper-items.py`, so it uses Commander's own modules,
version, and login. See openspec/changes/add-store-item-access/design.md.

Request, on standard input: one line of JSON, then, for a save, the secret as
the rest of the input, exactly, in UTF-8.

    {"op": "list-records"}
    {"op": "list-fields", "record": UID}
    {"op": "save-field", "record": UID, "field": FIELD}  + "\\n" + SECRET
    {"op": "add-record", "title": TITLE}                 + "\\n" + SECRET

FIELD is a Keeper isle mapping: {"custom": LABEL} or {"standard": TYPE}.

Reply, on standard output: one line of JSON with these keys only.

    {"status": STATUS}
    {"status": "ok", "records": [{"uid": UID, "title": TITLE, "type": TYPE}]}
    {"status": "ok", "fields": [{"kind": "standard" | "custom", "type": TYPE,
                                 "label": LABEL, "concealed": BOOL}]}
    {"status": "ok", "record": UID, "field": FIELD}   (save-field, add-record)

STATUS is one of ok, login-required, not-found, denied, unsupported-version,
failed. A listing holds names and kinds only; no reply holds a field value.
"""

import builtins
import copy
import getpass
import io
import json
import logging
import os
import re
import sys

# The Commander versions whose modules the tests run this helper against
# (test/keeper-items.test.js). Any other version replies unsupported-version.
SUPPORTED_VERSIONS = ('18.1.10', '18.1.11')

MAX_REQUEST = 4096
MAX_SECRET = 4096

# Standard fields that hold a secret, by field type. Keeper masks both.
STANDARD_SECRET_TYPES = ('password', 'secret')
CONCEALED_TYPES = ('password', 'secret')
REFERENCE_TYPES = ('fileRef', 'addressRef', 'cardRef', 'recordRef')
DENIED_CODES = ('RS_ACCESS_DENIED', 'access_denied', 'RS_SHARE_DENIED')
UID = re.compile(r'[A-Za-z0-9_-]{16,32}')


class Reply(Exception):
    def __init__(self, status):
        super().__init__(status)
        self.status = status


def need_input(*args, **kwargs):
    raise Reply('login-required')


def run(raw):
    """Answer one request. Takes standard input as a bytearray, returns the reply."""
    secret = None
    try:
        if len(raw) > MAX_REQUEST + 1 + MAX_SECRET:
            raise Reply('failed')
        check_version()
        request, secret = parse(raw)
        params = login()
        return OPERATIONS[request['op']](params, request, secret)
    except Reply as reply:
        return {'status': reply.status}
    except Exception as error:
        from keepercommander.error import KeeperApiError
        if isinstance(error, KeeperApiError) and error.result_code in DENIED_CODES:
            return {'status': 'denied'}
        return {'status': 'failed'}
    finally:
        if secret is not None:
            secret[:] = bytes(len(secret))


def check_version():
    import keepercommander
    if getattr(keepercommander, '__version__', None) not in SUPPORTED_VERSIONS:
        raise Reply('unsupported-version')


def parse(raw):
    head, newline, secret = raw.partition(b'\n')
    try:
        request = json.loads(head.decode('utf-8'))
    except ValueError:
        raise Reply('failed')
    if not isinstance(request, dict):
        raise Reply('failed')
    shape = SHAPES.get(request.get('op'))
    if shape is None or set(request) != shape:
        raise Reply('failed')
    if 'record' in request and not (isinstance(request['record'], str) and UID.fullmatch(request['record'])):
        raise Reply('failed')
    if 'field' in request:
        mapping(request['field'])
    if 'title' in request and not (isinstance(request['title'], str) and request['title'].strip()):
        raise Reply('failed')
    if request['op'] not in SECRET_OPERATIONS:
        if secret:
            secret[:] = bytes(len(secret))
            raise Reply('failed')
        return request, None
    try:
        blank = not newline or len(secret) > MAX_SECRET or not secret.decode('utf-8').strip()
    except UnicodeDecodeError:
        blank = True
    if blank:
        secret[:] = bytes(len(secret))
        raise Reply('failed')
    return request, secret


def mapping(field):
    """Return (kind, name) of an isle mapping {"custom": LABEL} or {"standard": TYPE}."""
    if not isinstance(field, dict) or len(field) != 1:
        raise Reply('failed')
    kind, name = next(iter(field.items()))
    if kind not in ('custom', 'standard') or not isinstance(name, str) or not name:
        raise Reply('failed')
    return kind, name


def login():
    """Log in with Commander's saved login, as `keeper get` does, without input."""
    builtins.input = need_input
    getpass.getpass = need_input
    from keepercommander import api, loginv3
    from keepercommander.__main__ import get_params_from_config
    from keepercommander.auth import login_steps

    params = get_params_from_config()
    params.batch_mode = True
    if not params.user or not params.device_token:
        raise Reply('login-required')
    config = params.config if isinstance(params.config, dict) else {}
    if config.get('user') == params.user and config.get('password'):
        params.password = config['password']
    no_input = type('NoInput', (login_steps.LoginUi,),
                    {name: need_input for name in login_steps.LoginUi.__abstractmethods__})
    try:
        loginv3.LoginV3Flow(no_input()).login(params)
    except loginv3.InvalidDeviceToken:
        raise Reply('login-required')
    if not params.session_token:
        raise Reply('login-required')
    api.sync_down(params, record_types=True)
    return params


def record_data(params, uid):
    stored = params.record_cache.get(uid)
    if not isinstance(stored, dict) or stored.get('version') != 3 or 'data_unencrypted' not in stored:
        raise Reply('not-found')
    data = json.loads(stored['data_unencrypted'])
    if not isinstance(data, dict):
        raise Reply('failed')
    return data


def text(value):
    return value if isinstance(value, str) else ''


def holds_secret(kind, field):
    """Whether a field can hold one secret string that an isle mapping selects."""
    from keepercommander import record_types
    if not isinstance(field, dict):
        return False
    field_type = text(field.get('type'))
    if kind == 'standard':
        return field_type in STANDARD_SECRET_TYPES
    known = record_types.FieldTypes.get(field_type)
    return (bool(text(field.get('label'))) and known is not None and known.value == ''
            and field_type not in REFERENCE_TYPES)


def secret_fields(data):
    """Yield (kind, index, field) for each field that a mapping selects unambiguously."""
    for kind, key, name_of in (('standard', 'fields', 'type'), ('custom', 'custom', 'label')):
        fields = data.get(key)
        if not isinstance(fields, list):
            continue
        candidates = [(i, f) for i, f in enumerate(fields) if holds_secret(kind, f)]
        names = [text(f.get(name_of)) for _, f in candidates]
        for index, field in candidates:
            if names.count(text(field.get(name_of))) == 1:
                yield kind, index, field


def list_records(params, request, secret):
    records = []
    for uid in params.record_cache:
        try:
            data = record_data(params, uid)
        except (Reply, ValueError):
            continue
        records.append({'uid': uid, 'title': text(data.get('title')), 'type': text(data.get('type'))})
    records.sort(key=lambda r: (r['title'].casefold(), r['uid']))
    return {'status': 'ok', 'records': records}


def list_fields(params, request, secret):
    data = record_data(params, request['record'])
    fields = [{'kind': kind, 'type': text(field.get('type')), 'label': text(field.get('label')),
               'concealed': text(field.get('type')) in CONCEALED_TYPES}
              for kind, _, field in secret_fields(data)]
    return {'status': 'ok', 'fields': fields}


def save_field(params, request, secret):
    from keepercommander import record_management, vault, vault_extensions
    uid = request['record']
    kind, name = mapping(request['field'])
    data = record_data(params, uid)
    key, name_of = ('fields', 'type') if kind == 'standard' else ('custom', 'label')
    index = next((i for k, i, f in secret_fields(data) if k == kind and text(f.get(name_of)) == name), None)
    if index is None:
        raise Reply('not-found')
    record = vault.KeeperRecord.load(params, uid)
    if not isinstance(record, vault.TypedRecord) or len(getattr(record, key)) != len(data[key]):
        raise Reply('failed')

    # Commander rebuilds a record's data from its parsed fields, which trims
    # labels and drops field keys that it does not model. Send the record's own
    # data with only the picked value replaced, so no other field changes.
    value = [secret.decode('utf-8')]
    changed = copy.deepcopy(data)
    changed[key][index]['value'] = value
    getattr(record, key)[index].value = value
    extract = vault_extensions.extract_typed_record_data
    vault_extensions.extract_typed_record_data = lambda r: changed if r is record else extract(r)
    try:
        record_management.update_record(params, record)
    finally:
        vault_extensions.extract_typed_record_data = extract
        getattr(record, key)[index].value = []
        changed[key][index]['value'] = []
    return {'status': 'ok', 'record': uid, 'field': {kind: name}}


def add_record(params, request, secret):
    from keepercommander import record_management, vault
    record = vault.TypedRecord()
    record.type_name = 'login'
    record.title = request['title']
    password = vault.TypedField.new_field('password', secret.decode('utf-8'))
    record.fields.append(password)
    try:
        record_management.add_record_to_folder(params, record)
    finally:
        password.value = []
    return {'status': 'ok', 'record': record.record_uid, 'field': {'standard': 'password'}}


OPERATIONS = {
    'list-records': list_records,
    'list-fields': list_fields,
    'save-field': save_field,
    'add-record': add_record,
}
SHAPES = {
    'list-records': {'op'},
    'list-fields': {'op', 'record'},
    'save-field': {'op', 'record', 'field'},
    'add-record': {'op', 'title'},
}
SECRET_OPERATIONS = ('save-field', 'add-record')


def main():
    logging.disable(logging.CRITICAL)
    # Only the reply reaches the app's pipe: anything that Commander prints goes
    # to standard error, which the app discards, and nothing more is read.
    reply_out = os.fdopen(os.dup(1), 'w')
    os.dup2(2, 1)
    raw = bytearray(sys.stdin.buffer.read(MAX_REQUEST + 1 + MAX_SECRET + 1))
    null = os.open(os.devnull, os.O_RDONLY)
    os.dup2(null, 0)
    sys.stdin = io.StringIO('')
    reply = run(raw)
    raw[:] = bytes(len(raw))
    reply_out.write(json.dumps(reply) + '\n')
    reply_out.flush()


if __name__ == '__main__':
    main()

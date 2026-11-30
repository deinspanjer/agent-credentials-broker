"""Run internal/items/keeper-items.py against one Commander version's modules.

Usage: PYTHON harness.py HELPER VERSION

Server calls are stubbed, and the network, child processes, and the keyring
are refused, so nothing reaches Keeper or the Keychain. HOME is a scratch
directory with a Commander configuration of its own.
"""

import importlib.util
import json
import os
import shutil
import socket
import subprocess
import sys
import tempfile
import unittest

HELPER, VERSION = sys.argv[1], sys.argv[2]
sys.dont_write_bytecode = True

HOME = tempfile.mkdtemp()
os.environ['HOME'] = HOME
for name in ('KEEPER_CONFIG_FILE', 'KEEPER_DATA_HOME', 'KEEPER_PASSWORD', 'KEEPER_CONFIG_STORAGE'):
    os.environ.pop(name, None)


def refuse(*args, **kwargs):
    raise AssertionError('refused: the test reaches no network, child process, or keyring')


socket.socket.connect = refuse
socket.create_connection = refuse
socket.getaddrinfo = refuse
subprocess.Popen.__init__ = refuse

import keyring  # noqa: E402  Commander's dependency; its macOS backend is the Keychain.
keyring.get_password = keyring.set_password = keyring.delete_password = refuse

import keepercommander  # noqa: E402
import keepercommander.params  # noqa: E402
from keepercommander import api, biometric, crypto, loginv3, utils  # noqa: E402
from keepercommander.proto import APIRequest_pb2, record_pb2  # noqa: E402

biometric.check_biometric_previously_used = lambda user: False

ALLOWED_STATUSES = {'ok', 'login-required', 'not-found', 'denied', 'unsupported-version', 'failed'}
NEW_SECRET = 'EXAMPLE-NEW-TOKEN-VALUE'
USER = 'user@example.invalid'

LOGIN_UID = utils.base64_url_encode(b'EXAMPLE-RECORD-1')
NOTES_UID = utils.base64_url_encode(b'EXAMPLE-RECORD-2')
LEGACY_UID = utils.base64_url_encode(b'EXAMPLE-RECORD-3')
MISSING_UID = utils.base64_url_encode(b'EXAMPLE-RECORD-4')
FIXTURES = {
    LOGIN_UID: (3, {
        'type': 'login', 'title': 'EXAMPLE-RECORD', 'notes': 'EXAMPLE-SECRET-NOTES',
        'fields': [
            {'type': 'login', 'value': ['EXAMPLE-SECRET-LOGIN']},
            {'type': 'password', 'value': ['EXAMPLE-SECRET-PASSWORD'], 'privacyScreen': True,
             'enforceGeneration': False, 'complexity': {'length': 20}},
            {'type': 'url', 'value': ['https://example.invalid/EXAMPLE-SECRET-URL']},
            {'type': 'oneTimeCode', 'value': []},
        ],
        'custom': [
            {'type': 'text', 'label': 'EXAMPLE LABEL', 'value': ['EXAMPLE-SECRET-CUSTOM']},
            {'type': 'secret', 'label': 'Password', 'value': ['EXAMPLE-SECRET-CUSTOM-PASSWORD']},
            {'type': 'text', 'label': 'SPACED ', 'value': ['EXAMPLE-SECRET-SPACED']},
            {'type': 'phone', 'label': 'Phone', 'value': [{'number': 'EXAMPLE-SECRET-PHONE'}]},
            {'type': 'text', 'label': 'TWICE', 'value': ['EXAMPLE-SECRET-TWICE-1']},
            {'type': 'text', 'label': 'TWICE', 'value': ['EXAMPLE-SECRET-TWICE-2']},
            {'type': 'text', 'value': ['EXAMPLE-SECRET-UNLABELLED']},
            {'type': 'text', 'label': 'MIXED', 'value': ['EXAMPLE-SECRET-MIXED']},
            {'type': 'date', 'label': 'MIXED', 'value': [0]},
        ],
    }),
    NOTES_UID: (3, {
        'type': 'encryptedNotes', 'title': 'OTHER-RECORD',
        'fields': [{'type': 'note', 'value': ['EXAMPLE-SECRET-NOTE']}], 'custom': [],
    }),
    LEGACY_UID: (2, {'title': 'LEGACY-RECORD', 'secret1': 'EXAMPLE-SECRET-LEGACY-LOGIN',
                     'secret2': 'EXAMPLE-SECRET-LEGACY'}),
}


def write_config(config):
    os.makedirs(os.path.join(HOME, '.keeper'), exist_ok=True)
    path = os.path.join(HOME, '.keeper', 'config.json')
    with open(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), 'w') as file:
        json.dump(config, file)


SAVED_LOGIN = {'user': USER, 'server': 'keepersecurity.com', 'config_storage': 'file',
               'device_token': utils.base64_url_encode(b'EXAMPLE-DEVICE-TOKEN'),
               'clone_code': utils.base64_url_encode(b'EXAMPLE-CLONE-CODE')}


class Server:
    """Stands in for Keeper: records each request and answers from fixtures."""

    def __init__(self, test, login_state=None, modify_status=record_pb2.RS_SUCCESS, confirm=True,
                 sync_fails_after_write=False):
        self.requests = []
        self.modify_status = modify_status
        self.confirm = confirm
        self.sync_fails_after_write = sync_fails_after_write
        self.keys = {uid: os.urandom(32) for uid in FIXTURES}
        self.data_key = os.urandom(32)
        test.patch(loginv3.LoginV3API, 'startLoginMessage', staticmethod(self.start_login))
        test.patch(api, 'sync_down', self.sync_down)
        test.patch(api, 'communicate_rest', self.communicate_rest)
        test.patch(api, 'communicate', self.communicate)
        if login_state is None:
            test.patch(loginv3.LoginV3Flow, 'login', lambda flow, params, **kwargs: self.logged_in(params))
        self.login_state = login_state

    def logged_in(self, params):
        self.requests.append('login')
        params.session_token = 'EXAMPLE-SESSION'
        params.data_key = self.data_key

    def start_login(self, params, device_token, cloneCode=None, loginType='NORMAL'):
        self.requests.append('authentication/start_login')
        response = APIRequest_pb2.LoginResponse()
        response.loginState = self.login_state
        response.encryptedLoginToken = b'EXAMPLE-LOGIN-TOKEN'
        if self.login_state == APIRequest_pb2.REQUIRES_AUTH_HASH:
            salt = response.salt.add()
            salt.iterations = 1000
            salt.salt = b'EXAMPLE-SALT'
            salt.name = 'Master password'
        return response

    def sync_down(self, params, record_types=False):
        if self.sync_fails_after_write and self.writes('vault/records_update'):
            raise ConnectionError('EXAMPLE sync failure')
        self.requests.append('sync_down')
        if params.record_cache:
            return
        for uid, (version, data) in FIXTURES.items():
            params.record_cache[uid] = {
                'record_uid': uid, 'version': version, 'revision': 10, 'shared': False,
                'client_modified_time': 0, 'record_key_unencrypted': self.keys[uid],
                'data_unencrypted': json.dumps(data).encode(),
            }

    def communicate_rest(self, params, request, endpoint, *, rs_type=None, **kwargs):
        self.requests.append((endpoint, request))
        if endpoint not in ('vault/records_update', 'vault/records_add'):
            raise AssertionError(f'unexpected request {endpoint}')
        response = record_pb2.RecordsModifyResponse()
        response.revision = 11
        if self.confirm:
            status = response.records.add()
            status.record_uid = request.records[0].record_uid
            status.status = self.modify_status
        return response

    def communicate(self, params, request, **kwargs):
        raise AssertionError(f'unexpected request {request.get("command")}')

    def writes(self, endpoint):
        return [request for item in self.requests if isinstance(item, tuple) and item[0] == endpoint
                for request in [item[1]]]


def load_helper():
    spec = importlib.util.spec_from_file_location('keeper_items', HELPER)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class HelperTest(unittest.TestCase):
    def setUp(self):
        self.patches = []
        self.helper = load_helper()
        write_config(SAVED_LOGIN)

    def tearDown(self):
        for target, name, value in reversed(self.patches):
            setattr(target, name, value)
        shutil.rmtree(os.path.join(HOME, '.keeper'), ignore_errors=True)

    def patch(self, target, name, value):
        self.patches.append((target, name, getattr(target, name)))
        setattr(target, name, value)

    def ask(self, request, secret=None):
        raw = json.dumps(request).encode()
        if secret is not None:
            raw += b'\n' + secret.encode()
        reply = self.helper.run(bytearray(raw))
        self.check_shape(reply)
        return reply

    def check_shape(self, reply):
        self.assertIsInstance(reply, dict)
        self.assertIn(reply.get('status'), ALLOWED_STATUSES)
        self.assertLessEqual(set(reply), {'status', 'records', 'fields', 'record', 'field'})
        for record in reply.get('records', []):
            self.assertEqual(set(record), {'uid', 'title', 'type'})
            self.assertTrue(all(isinstance(v, str) for v in record.values()))
        for field in reply.get('fields', []):
            self.assertEqual(set(field), {'kind', 'type', 'label', 'concealed'})
            self.assertIn(field['kind'], ('standard', 'custom'))
            self.assertIsInstance(field['concealed'], bool)
        if 'field' in reply:
            self.assertEqual(len(reply['field']), 1)
            self.assertIn(next(iter(reply['field'])), ('custom', 'standard'))
        text = json.dumps(reply)
        self.assertNotIn('EXAMPLE-SECRET', text)
        self.assertNotIn(NEW_SECRET, text)

    def record_data(self, server, update):
        return json.loads(crypto.decrypt_aes_v2(update.data, server.keys[LOGIN_UID]))

    def test_runs_against_the_expected_version(self):
        self.assertEqual(keepercommander.__version__, VERSION)
        self.assertIn(VERSION, self.helper.SUPPORTED_VERSIONS)

    def test_list_records_holds_names_only(self):
        Server(self)
        reply = self.ask({'op': 'list-records'})
        self.assertEqual(reply, {'status': 'ok', 'records': [
            {'uid': LOGIN_UID, 'title': 'EXAMPLE-RECORD', 'type': 'login'},
            {'uid': NOTES_UID, 'title': 'OTHER-RECORD', 'type': 'encryptedNotes'},
        ]})

    def test_list_fields_shows_standard_and_custom_fields_by_exact_name(self):
        Server(self)
        reply = self.ask({'op': 'list-fields', 'record': LOGIN_UID})
        self.assertEqual(reply, {'status': 'ok', 'fields': [
            {'kind': 'standard', 'type': 'password', 'label': '', 'concealed': True},
            {'kind': 'custom', 'type': 'text', 'label': 'EXAMPLE LABEL', 'concealed': False},
            {'kind': 'custom', 'type': 'secret', 'label': 'Password', 'concealed': True},
            {'kind': 'custom', 'type': 'text', 'label': 'SPACED ', 'concealed': False},
        ]})

    def test_a_record_without_a_secret_field_lists_no_field(self):
        Server(self)
        self.assertEqual(self.ask({'op': 'list-fields', 'record': NOTES_UID}), {'status': 'ok', 'fields': []})

    def test_an_unknown_record_is_not_found(self):
        Server(self)
        self.assertEqual(self.ask({'op': 'list-fields', 'record': MISSING_UID}),
                         {'status': 'not-found'})
        self.assertEqual(self.ask({'op': 'list-fields', 'record': LEGACY_UID}), {'status': 'not-found'})

    def check_save(self, field, key, index):
        server = Server(self)
        reply = self.ask({'op': 'save-field', 'record': LOGIN_UID, 'field': field}, NEW_SECRET)
        self.assertEqual(reply, {'status': 'ok', 'record': LOGIN_UID, 'field': field})
        updates = server.writes('vault/records_update')
        self.assertEqual(len(updates), 1)
        self.assertEqual(len(updates[0].records), 1)
        update = updates[0].records[0]
        self.assertEqual(utils.base64_url_encode(update.record_uid), LOGIN_UID)
        expected = json.loads(json.dumps(FIXTURES[LOGIN_UID][1]))
        expected[key][index]['value'] = [NEW_SECRET]
        self.assertEqual(self.record_data(server, update), expected)

    def test_save_field_changes_only_a_custom_field(self):
        self.check_save({'custom': 'EXAMPLE LABEL'}, 'custom', 0)

    def test_save_field_keeps_a_label_with_a_trailing_space(self):
        self.check_save({'custom': 'SPACED '}, 'custom', 2)

    def test_save_field_changes_only_the_standard_password(self):
        self.check_save({'standard': 'password'}, 'fields', 1)

    def test_save_field_refuses_a_field_that_a_mapping_cannot_select(self):
        for field in ({'custom': 'TWICE'}, {'custom': 'MIXED'}, {'custom': 'Phone'}, {'custom': 'SPACED'},
                      {'standard': 'login'}, {'standard': 'secret'}):
            server = Server(self)
            reply = self.ask({'op': 'save-field', 'record': LOGIN_UID, 'field': field}, NEW_SECRET)
            self.assertEqual(reply, {'status': 'not-found'}, field)
            self.assertEqual(server.writes('vault/records_update'), [])

    def test_a_denied_save_replies_denied(self):
        Server(self, modify_status=record_pb2.RS_ACCESS_DENIED)
        reply = self.ask({'op': 'save-field', 'record': LOGIN_UID, 'field': {'custom': 'EXAMPLE LABEL'}},
                         NEW_SECRET)
        self.assertEqual(reply, {'status': 'denied'})

    def test_an_unconfirmed_save_fails(self):
        for op, secret_request in (('save-field', {'op': 'save-field', 'record': LOGIN_UID,
                                                   'field': {'custom': 'EXAMPLE LABEL'}}),
                                   ('add-record', {'op': 'add-record', 'title': 'EXAMPLE-ITEM'})):
            Server(self, confirm=False)
            self.assertEqual(self.ask(secret_request, NEW_SECRET), {'status': 'failed'}, op)

    def test_a_confirmed_save_stays_ok_when_a_later_step_fails(self):
        server = Server(self, sync_fails_after_write=True)
        reply = self.ask({'op': 'save-field', 'record': LOGIN_UID, 'field': {'standard': 'password'}}, NEW_SECRET)
        self.assertEqual(reply, {'status': 'ok', 'record': LOGIN_UID, 'field': {'standard': 'password'}})
        self.assertEqual(len(server.writes('vault/records_update')), 1)

    def test_a_write_sends_one_request_without_redirects(self):
        import requests
        posts = []
        recorder = lambda url, *args, **kwargs: posts.append((url, kwargs))
        self.patch(requests, 'post', recorder)
        url = 'https://keepersecurity.com/api/rest/vault/records_add'
        resend = lambda: [requests.post(url, data=b'1'), requests.post(url, data=b'1')]
        params = keepercommander.params.KeeperParams()
        with self.assertRaises(self.helper.Reply) as raised:
            self.helper.write_once(params, 'vault/records_add', LOGIN_UID, resend)
        self.assertEqual(raised.exception.status, 'failed')
        self.assertEqual(posts, [(url, {'data': b'1', 'allow_redirects': False})])
        self.assertTrue(params.rest_context.fail_on_throttle)
        self.assertIs(requests.post, recorder)

    def test_add_record_saves_a_login_record_with_the_secret_as_its_password(self):
        server = Server(self)
        reply = self.ask({'op': 'add-record', 'title': 'EXAMPLE-ITEM'}, NEW_SECRET)
        self.assertEqual(reply['status'], 'ok')
        self.assertEqual(reply['field'], {'standard': 'password'})
        adds = server.writes('vault/records_add')
        self.assertEqual(len(adds), 1)
        add = adds[0].records[0]
        self.assertEqual(utils.base64_url_encode(add.record_uid), reply['record'])
        record_key = crypto.decrypt_aes_v2(add.record_key, server.data_key)
        self.assertEqual(json.loads(crypto.decrypt_aes_v2(add.data, record_key)), {
            'type': 'login', 'title': 'EXAMPLE-ITEM', 'notes': '',
            'fields': [{'type': 'password', 'value': [NEW_SECRET]}], 'custom': [],
        })

    def test_a_malformed_request_fails_without_a_server_call(self):
        server = Server(self)
        for request, secret in (
            ({'op': 'list-vaults'}, None),
            ({'op': 'list-records', 'filter': 'EXAMPLE'}, None),
            ({'op': 'list-records'}, NEW_SECRET),
            ({'op': 'save-field', 'record': LOGIN_UID, 'field': {'custom': 'EXAMPLE LABEL'}}, None),
            ({'op': 'save-field', 'record': LOGIN_UID, 'field': {'custom': 'EXAMPLE LABEL'}}, '  \n'),
            ({'op': 'save-field', 'record': LOGIN_UID, 'field': 'EXAMPLE LABEL'}, NEW_SECRET),
            ({'op': 'save-field', 'record': LOGIN_UID,
              'field': {'custom': 'EXAMPLE LABEL', 'standard': 'password'}}, NEW_SECRET),
            ({'op': 'add-record', 'title': ''}, NEW_SECRET),
            ({'op': 'add-record', 'title': 'EXAMPLE-ITEM'}, 'x' * 4097),
        ):
            self.assertEqual(self.ask(request, secret), {'status': 'failed'}, request)
        self.assertEqual(server.requests, [])

    def test_a_version_outside_the_range_replies_unsupported_version(self):
        server = Server(self)
        for version in ('18.1.9', '18.2.0', '19.0.0', None):
            self.patch(keepercommander, '__version__', version)
            self.assertEqual(self.ask({'op': 'list-records'}), {'status': 'unsupported-version'})
        self.assertEqual(server.requests, [])

    def test_a_login_that_needs_input_replies_login_required(self):
        for state in (APIRequest_pb2.DEVICE_APPROVAL_REQUIRED, APIRequest_pb2.REQUIRES_2FA,
                      APIRequest_pb2.REQUIRES_AUTH_HASH):
            server = Server(self, login_state=state)
            reply = self.ask({'op': 'save-field', 'record': LOGIN_UID, 'field': {'standard': 'password'}},
                             NEW_SECRET)
            self.assertEqual(reply, {'status': 'login-required'}, state)
            self.assertEqual(server.requests, ['authentication/start_login'], state)

    def test_no_saved_login_replies_login_required(self):
        server = Server(self, login_state=APIRequest_pb2.LOGGED_IN)
        write_config({'server': 'keepersecurity.com', 'config_storage': 'file'})
        self.assertEqual(self.ask({'op': 'list-records'}), {'status': 'login-required'})
        self.assertEqual(server.requests, [])


if __name__ == '__main__':
    unittest.main(argv=[sys.argv[0], '-v'])

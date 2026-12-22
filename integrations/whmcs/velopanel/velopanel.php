<?php
if (!defined('WHMCS')) { die('WHMCS required'); }

function velopanel_MetaData() {
    return ['DisplayName' => 'VeloPanel', 'APIVersion' => '1.1', 'RequiresServer' => true];
}
function velopanel_ConfigOptions() {
    return ['Plan' => ['Type' => 'text', 'Size' => '32', 'Description' => 'Exact VeloPanel plan name']];
}
function velopanel_request($params, $action) {
    $host = $params['serverhostname'];
    $token = $params['serverpassword'];
    if (!filter_var($host, FILTER_VALIDATE_DOMAIN, FILTER_FLAG_HOSTNAME) || strlen($token) < 32) {
        return 'Check the server hostname and billing token.';
    }
    $data = ['Action' => $action, 'Domain' => $params['domain'], 'Package' => $params['configoption1']];
    if ($action === 'create') {
        $data['Username'] = $params['username'];
        $data['Password'] = $params['password'];
    }
    $ch = curl_init('https://' . $host . ':8443/api/v1/provision');
    curl_setopt_array($ch, [
        CURLOPT_POST => true, CURLOPT_RETURNTRANSFER => true, CURLOPT_TIMEOUT => 120,
        CURLOPT_HTTPHEADER => ['Content-Type: application/json', 'Authorization: Bearer ' . $token],
        CURLOPT_POSTFIELDS => json_encode($data),
        CURLOPT_SSL_VERIFYPEER => true, CURLOPT_SSL_VERIFYHOST => 2
    ]);
    $result = json_decode(curl_exec($ch), true);
    $status = curl_getinfo($ch, CURLINFO_HTTP_CODE);
    return $status == 200 && !empty($result['success']) ? 'success' : 'VeloPanel request failed (HTTP ' . $status . '). Check panel activity.';
}
function velopanel_CreateAccount($params) { return velopanel_request($params, 'create'); }
function velopanel_SuspendAccount($params) { return velopanel_request($params, 'suspend'); }
function velopanel_UnsuspendAccount($params) { return velopanel_request($params, 'resume'); }
function velopanel_ChangePackage($params) { return velopanel_request($params, 'package'); }

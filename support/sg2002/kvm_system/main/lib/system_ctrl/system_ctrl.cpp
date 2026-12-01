#include "system_ctrl.h"

#include <errno.h>
#include <fcntl.h>
#include <sys/random.h>
#include <unistd.h>

using namespace maix;
using namespace maix::sys;

extern kvm_sys_state_t kvm_sys_state;
extern kvm_oled_state_t kvm_oled_state;

void gen_hostapd_conf(char* ap_ssid)
{
	char file_data[300] = {0};
	FILE * fp;
	sprintf(file_data, "ctrl_interface=/var/run/hostapd\nctrl_interface_group=0\nssid=NanoKVM\nhw_mode=g\nchannel=1\nbeacon_int=100\ndtim_period=2\nmax_num_sta=255\nrts_threshold=-1\nfragm_threshold=-1\nmacaddr_acl=0\nauth_algs=3\nwpa=2\nwpa_passphrase=%s\nieee80211n=1\n", ap_ssid);
	fp = fopen("/etc/hostapd.conf", "w");
	fwrite(file_data, sizeof(file_data) , 1, fp );
	fclose(fp);
}

void gen_udhcpd_conf()
{
	char file_data[300] = {0};
	FILE * fp;
	sprintf(file_data, "start 10.10.10.100\nend 10.10.10.200\ninterface wlan0\npidfile /var/run/udhcpd.wlan0.pid\nlease_file /var/lib/misc/udhcpd.wlan0.leases\noption subnet 255.255.255.0\noption lease 864000\n");
	fp = fopen("/etc/udhcpd.wlan0.conf", "w");
	fwrite(file_data, sizeof(file_data) , 1, fp );
	fclose(fp);
}

void gen_dnsmasq_conf()
{
	char file_data[300] = {0};
	FILE * fp;
	sprintf(file_data, "bind-interfaces\ninterface=wlan0\ndhcp-range=10.10.10.2,10.10.10.254\naddress=/#/10.0.0.1\n");
	fp = fopen("/etc/udhcpd.wlan0.conf", "w");
	fwrite(file_data, sizeof(file_data) , 1, fp );
	fclose(fp);
}

uint8_t sta_connect_ap(void)
{
	uint8_t RW_Data[10];	
	FILE *fp;
	fp = popen("hostapd_cli all sta | grep aid", "r");
	fgets((char*)RW_Data, 2, fp);
	pclose(fp);
	if(RW_Data[0] == 'a') return 1;
	else return 0;
}

uint8_t ssid_pass_ok(void)
{
	if(access("/kvmapp/kvm/wifi_try_connect", F_OK) == 0) return 1;
	else return 0;
}

uint8_t wifi_connected(void)
{
	uint8_t RW_Data[20];	
	FILE *fp;
	fp = popen("wpa_cli -i wlan0 status | grep \"wpa_state\"", "r");
	fgets((char*)RW_Data, 15, fp);
	pclose(fp);
	if(RW_Data[10] == 'S') return 0;
	else if(RW_Data[10] == 'C') return 1;
	else return 0;
}

void kvm_start_wifi_config_process(void)
{
	if(kvm_sys_state.wifi_config_process == -1){
		// printf("[kvmw]开始配置wifi\n");
		kvm_sys_state.wifi_config_process = 0;
		kvm_sys_state.sub_page = 0;
	}
}

void kvm_wifi_web_config_process()
{
	if(ssid_pass_ok()){
		system("rm /kvmapp/kvm/wifi_try_connect");
		system("/etc/init.d/S30wifi restart");
		kvm_sys_state.wifi_config_process = 3;
		// 尝试连接wifi
		if(kvm_sys_state.wifi_config_process == 3){
			// time::sleep_ms(WIFI_CONNECTION_DELAY);
			if(wifi_connected()){
				// 连上了
				kvm_sys_state.wifi_config_process = -1;
			} else {
				// 没连上
				kvm_sys_state.wifi_config_process = 0;
			}
		}
	}
}

// The Wi-Fi AP key is the WPA2 passphrase of the setup network and the key
// for /api/network/wifi, which takes no login. It used to be four digits
// from rand() seeded with the clock, each written twice: 7,290 keys, found
// offline from one captured handshake in moments, and with it the home
// network's password the user then sends over the setup network.
//
// Ten characters from 32 that the OLED's 6x8 font cannot confuse (no 0, 1,
// l or o) give 50 bits. Ten is what fits across the 64-pixel panel.
#define AP_KEY_LEN 10
static const char ap_key_alphabet[] = "abcdefghijkmnpqrstuvwxyz23456789";

// ap_key_random fills buf with n random bytes from the kernel.
static bool ap_key_random(unsigned char *buf, size_t n)
{
	size_t got = 0;
	while (got < n) {
		ssize_t r = getrandom(buf + got, n - got, 0);
		if (r < 0) {
			if (errno == EINTR) continue;
			return false;
		}
		got += (size_t)r;
	}
	return true;
}

// ap_key_generate writes a new key and its NUL into key.
static bool ap_key_generate(char *key)
{
	static_assert(sizeof(ap_key_alphabet) - 1 == 32, "the mask below needs 32 symbols");
	unsigned char bytes[AP_KEY_LEN];
	if (!ap_key_random(bytes, sizeof(bytes))) return false;
	for (int i = 0; i < AP_KEY_LEN; i++) {
		// 256 is a multiple of 32, so the mask takes every symbol equally.
		key[i] = ap_key_alphabet[bytes[i] & 31];
	}
	key[AP_KEY_LEN] = '\0';
	return true;
}

// ap_write_file replaces path with data, readable by root alone, by writing
// a copy and renaming it over the file, so a reader never sees half of it.
static bool ap_write_file(const char *path, const char *data)
{
	char tmp[128];
	snprintf(tmp, sizeof(tmp), "%s.tmp", path);
	int fd = open(tmp, O_WRONLY | O_CREAT | O_TRUNC | O_CLOEXEC, 0600);
	if (fd < 0) return false;
	size_t len = strlen(data);
	bool ok = write(fd, data, len) == (ssize_t)len && fsync(fd) == 0;
	// O_CREAT keeps the mode of a file left over from an earlier attempt.
	ok = fchmod(fd, 0600) == 0 && ok;
	ok = close(fd) == 0 && ok;
	if (!ok || rename(tmp, path) != 0) {
		unlink(tmp);
		return false;
	}
	return true;
}

void kvm_wifi_config_process()
{
	static char pass_line[AP_KEY_LEN + 2];
	switch(kvm_sys_state.wifi_config_process){
		case -1:
			// printf("[kvms]Not in the process of configuring WiFi\n");
			break;
		case 0: // 启动wifi
			if (!ap_key_generate(kvm_sys_state.wifi_ap_pass)) {
				printf("[kvms]no random bytes for the Wi-Fi AP key: %s\n", strerror(errno));
				break;
			}
			snprintf(pass_line, sizeof(pass_line), "%s\n", kvm_sys_state.wifi_ap_pass);
			if (!ap_write_file("/kvmapp/kvm/ap.ssid", "NanoKVM\n") ||
			    !ap_write_file("/kvmapp/kvm/ap.pass", pass_line)) {
				printf("[kvms]could not write the Wi-Fi AP settings: %s\n", strerror(errno));
				break;
			}
			system("/etc/init.d/S30wifi ap");

			kvm_sys_state.wifi_config_process = 1;
			kvm_sys_state.sub_page = 1;
			break;
		case 1: // 等待设备连接
			if(sta_connect_ap()){
				kvm_sys_state.wifi_config_process = 2;
				kvm_sys_state.sub_page = 3;
			}
			break;
		case 2: // 等待输入帐号密码
			if(ssid_pass_ok()){
				system("rm /kvmapp/kvm/wifi_try_connect");
				system("/etc/init.d/S30wifi restart");
				kvm_sys_state.wifi_config_process = 3;
				kvm_sys_state.sub_page = 5;
			}
			break;
		case 3: // 尝试连接wifi
			time::sleep_ms(WIFI_CONNECTION_DELAY);
			if(wifi_connected()){
				// 连上了
				kvm_sys_state.wifi_config_process = -1;
				kvm_sys_state.page = 0;
				kvm_sys_state.sub_page = 0;
			} else {
				// 没连上
				kvm_sys_state.wifi_config_process = 0;
				kvm_sys_state.sub_page = 0;
			}
			break;
	}
}

uint8_t kvm_reset_password(void)
{
	FILE *fp = popen("bash", "w");
    if (fp == NULL) {
        perror("popen");
        return 0;
    }

    fputs("passwd root\n", fp);
	time::sleep_ms(10);
    fputs("root\n", fp);
	time::sleep_ms(10);
    fputs("root\n", fp);
	time::sleep_ms(10);
    fputs("rm /etc/kvm/pwd\n", fp);
	time::sleep_ms(10);
	// The reset puts admin/admin back, so a first-boot password still on the
	// card or the panel would offer one that no longer works.
    fputs("rm -f /etc/kvm/first-boot-password /boot/ironkvm-first-password.txt\n", fp);
	time::sleep_ms(10);
    fputs("sync\n", fp);
	time::sleep_ms(10);
    fputs("exit\n", fp); // 退出 bash

    if (pclose(fp) == -1) {
        perror("pclose");
        return 1;
    }
    return 0;
}
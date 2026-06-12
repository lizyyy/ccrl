Name:           smartdns
Version:        1.2020.09.08
Release:        2235%{?dist}
Summary:        smartdns

License:        GPL 3.0
URL:            https://github.com/pymumu/smartdns
Source0:        %{name}-%{version}.tar.gz

BuildRequires:  glibc
BuildRequires:  centos-release >= 7
BuildRequires:  openssl-devel
Requires:       glibc
Requires:       openssl
Requires:       systemd

%description
A local DNS server to obtain the fastest website IP for the best Internet experience.

%prep
%setup -q

%build
cd src
make %{?_smp_mflags}

%install
rm -rf $RPM_BUILD_ROOT

# Build the generated service file with RedHat sysconfig path
make systemd/smartdns.service SYSCONFDEFAULTDIR=%{_sysconfdir}/sysconfig

%{__install} -D -m 755 src/smartdns $RPM_BUILD_ROOT%{_sbindir}/smartdns
%{__install} -D -m 644 etc/smartdns/smartdns.conf $RPM_BUILD_ROOT%{_sysconfdir}/smartdns/smartdns.conf
%{__install} -D -m 644 systemd/smartdns.service $RPM_BUILD_ROOT%{_unitdir}/smartdns.service
%{__install} -D -m 644 etc/default/smartdns $RPM_BUILD_ROOT%{_sysconfdir}/sysconfig/smartdns
%{__install} -D -m 755 etc/init.d/smartdns $RPM_BUILD_ROOT%{_sysconfdir}/init.d/smartdns


%files
%defattr(-,root,root,-)
%{_sbindir}/smartdns
%config(noreplace) %{_sysconfdir}/smartdns/smartdns.conf
%config(noreplace) %{_sysconfdir}/sysconfig/smartdns
%{_sysconfdir}/init.d/smartdns
%{_unitdir}/smartdns.service

%post
%systemd_post %{name}.service

%preun
%systemd_preun %{name}.service

%postun
%systemd_postun_with_restart %{name}.service

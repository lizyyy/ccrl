//System Includes
#include <mutex>
#include <string>
#include <thread>
#include <chrono>
#include <memory>
#include <cstdio>
#include <fstream>
#include <stdexcept>
#include <system_error>
#include <condition_variable>
#include <unistd.h>

//Project Includes
#include <restbed>

//External Includes
#include <asio.hpp>
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::mutex;
using std::string;
using std::thread;
using std::exception;
using std::shared_ptr;
using std::error_code;
using std::make_shared;
using std::unique_lock;
using std::condition_variable;
using std::chrono::seconds;
using std::chrono::milliseconds;

//Project Namespaces
using namespace restbed;

//External Namespaces
using asio::io_context;
using asio::local::stream_protocol;

namespace
{
    const string g_socket_path = "/tmp/restbed_ipc_stale_socket_test.sock";

    void cleanup_socket( void )
    {
        ::remove( g_socket_path.data( ) );
    }

    // Helper: start a service, wait for ready, then stop it.
    void run_and_stop_service( shared_ptr< Settings > settings )
    {
        mutex mtx;
        condition_variable cv;
        bool ready = false;
        shared_ptr< thread > worker;

        Service service;
        service.set_ready_handler( [ & ]( Service & svc )
        {
            {
                unique_lock< mutex > lock( mtx );
                ready = true;
                cv.notify_all( );
            }

            worker = make_shared< thread >( [ &svc ]( )
            {
                svc.stop( );
            } );
        } );

        service.start( settings );

        if ( worker )
        {
            worker->join( );
        }
    }
}

TEST_CASE( "ipc startup removes stale socket from crashed process", "[ipc]" )
{
    cleanup_socket( );

    // Simulate a stale socket left behind by a crashed process:
    // create a listening socket, then close it without unlinking.
    {
        io_context io;
        stream_protocol::acceptor acceptor( io, stream_protocol::endpoint( g_socket_path ) );
        acceptor.listen( 1 );
        // Close without removing the file — simulates a crash.
        error_code ec;
        acceptor.close( ec );
    }

    // The socket file should still exist on disk.
    REQUIRE( ::access( g_socket_path.data( ), F_OK ) == 0 );

    // Service should detect the socket is stale and start successfully.
    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );
    settings->set_ipc_path( g_socket_path );

    REQUIRE_NOTHROW( run_and_stop_service( settings ) );

    // After graceful stop the socket file should be cleaned up.
    REQUIRE( ::access( g_socket_path.data( ), F_OK ) != 0 );
}

TEST_CASE( "ipc startup refuses to remove socket owned by live service", "[ipc]" )
{
    cleanup_socket( );

    // Start a live IPC acceptor to simulate another running service.
    io_context io;
    stream_protocol::acceptor live_acceptor( io, stream_protocol::endpoint( g_socket_path ) );
    live_acceptor.listen( 1 );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );
    settings->set_ipc_path( g_socket_path );

    Service service;
    REQUIRE_THROWS_AS( service.start( settings ), std::runtime_error );

    // The original acceptor should still be intact.
    REQUIRE( live_acceptor.is_open( ) );

    error_code ec;
    live_acceptor.close( ec );
    cleanup_socket( );
}

TEST_CASE( "ipc stop removes socket file for clean restart", "[ipc]" )
{
    cleanup_socket( );

    auto settings = make_shared< Settings >( );
    settings->set_port( 0 );
    settings->set_ipc_path( g_socket_path );

    // First run
    run_and_stop_service( settings );

    // Socket file should be gone after graceful stop.
    REQUIRE( ::access( g_socket_path.data( ), F_OK ) != 0 );

    // Second run should succeed without any manual cleanup.
    REQUIRE_NOTHROW( run_and_stop_service( settings ) );

    REQUIRE( ::access( g_socket_path.data( ), F_OK ) != 0 );
}

int main( int argc, char* argv[] )
{
    return Catch::Session( ).run( argc, argv );
}

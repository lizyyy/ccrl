//System Includes
#include <map>
#include <string>

//Project Includes
#include <restbed>

//External Includes
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::string;
using std::multimap;

//Project Namespaces
using namespace restbed;

//External Namespaces

TEST_CASE( "query parameter parsing handles bare keys, empty values, and duplicates", "[uri]" )
{
    // The canonical mixed scenario: bare key, explicit empty, duplicate with value
    SECTION( "mixed bare key, explicit empty value, and duplicate key" )
    {
        Uri uri( "http://example.com?flag&name=&name=bob" );
        const auto params = uri.get_query_parameters( );

        REQUIRE( params.size( ) == 3 );

        // Bare key "flag" must be present with empty value
        auto flag_it = params.find( "flag" );
        REQUIRE( flag_it not_eq params.end( ) );
        REQUIRE( flag_it->second == "" );

        // "name" must appear twice: once empty (from name=), once "bob"
        auto range = params.equal_range( "name" );
        int count = 0;
        bool has_empty = false;
        bool has_bob = false;

        for ( auto it = range.first; it not_eq range.second; ++it )
        {
            count++;

            if ( it->second == "" )
            {
                has_empty = true;
            }

            if ( it->second == "bob" )
            {
                has_bob = true;
            }
        }

        REQUIRE( count == 2 );
        REQUIRE( has_empty );
        REQUIRE( has_bob );
    }

    // Bare key alone
    SECTION( "bare key without equals sign" )
    {
        Uri uri( "http://example.com?verbose" );
        const auto params = uri.get_query_parameters( );

        REQUIRE( params.size( ) == 1 );
        REQUIRE( params.begin( )->first == "verbose" );
        REQUIRE( params.begin( )->second == "" );
    }

    // Multiple bare keys
    SECTION( "multiple bare keys" )
    {
        Uri uri( "http://example.com?debug&verbose&trace" );
        const auto params = uri.get_query_parameters( );

        REQUIRE( params.size( ) == 3 );
        REQUIRE( params.count( "debug" ) == 1 );
        REQUIRE( params.count( "verbose" ) == 1 );
        REQUIRE( params.count( "trace" ) == 1 );
    }

    // Explicit empty value must not be discarded
    SECTION( "explicit empty value with equals sign" )
    {
        Uri uri( "http://example.com?token=" );
        const auto params = uri.get_query_parameters( );

        REQUIRE( params.size( ) == 1 );
        REQUIRE( params.begin( )->first == "token" );
        REQUIRE( params.begin( )->second == "" );
    }

    // Duplicate keys must all be preserved
    SECTION( "duplicate keys preserve all values" )
    {
        Uri uri( "http://example.com?tag=a&tag=b&tag=c" );
        const auto params = uri.get_query_parameters( );

        REQUIRE( params.size( ) == 3 );
        REQUIRE( params.count( "tag" ) == 3 );

        auto range = params.equal_range( "tag" );
        auto it = range.first;
        REQUIRE( it->second == "a" );
        ++it;
        REQUIRE( it->second == "b" );
        ++it;
        REQUIRE( it->second == "c" );
    }

    // URL decoding must still work for both names and values
    SECTION( "percent-encoded names and values" )
    {
        Uri uri( "http://example.com?hello%20world=foo%20bar" );
        const auto params = uri.get_query_parameters( );

        REQUIRE( params.size( ) == 1 );
        REQUIRE( params.begin( )->first == "hello world" );
        REQUIRE( params.begin( )->second == "foo bar" );
    }

    SECTION( "plus-as-space decoding preserved" )
    {
        Uri uri( "http://example.com?q=Corvusoft+Solutions" );
        const auto params = uri.get_query_parameters( );

        REQUIRE( params.size( ) == 1 );
        REQUIRE( params.begin( )->second == "Corvusoft Solutions" );
    }

    // Equals sign inside value must not split further
    SECTION( "equals sign in value" )
    {
        Uri uri( "http://example.com?expr=a=b" );
        const auto params = uri.get_query_parameters( );

        REQUIRE( params.size( ) == 1 );
        REQUIRE( params.begin( )->first == "expr" );
        REQUIRE( params.begin( )->second == "a=b" );
    }

    // Consecutive ampersands produce no spurious empty entries
    SECTION( "consecutive ampersands skipped" )
    {
        Uri uri( "http://example.com?a=1&&b=2" );
        const auto params = uri.get_query_parameters( );

        REQUIRE( params.size( ) == 2 );
    }

    // Trailing ampersand is harmless
    SECTION( "trailing ampersand" )
    {
        Uri uri( "http://example.com?a=1&" );
        const auto params = uri.get_query_parameters( );

        REQUIRE( params.size( ) == 1 );
    }

    // URL decoding works alongside bare keys and duplicates
    SECTION( "decoding combined with duplicates and bare keys" )
    {
        Uri uri( "http://example.com?debug&lang=en%2DUS&lang=fr%2DFR" );
        const auto params = uri.get_query_parameters( );

        REQUIRE( params.size( ) == 3 );

        auto debug_it = params.find( "debug" );
        REQUIRE( debug_it not_eq params.end( ) );
        REQUIRE( debug_it->second == "" );

        auto range = params.equal_range( "lang" );
        int count = 0;
        bool has_en = false;
        bool has_fr = false;

        for ( auto it = range.first; it not_eq range.second; ++it )
        {
            count++;

            if ( it->second == "en-US" )
            {
                has_en = true;
            }

            if ( it->second == "fr-FR" )
            {
                has_fr = true;
            }
        }

        REQUIRE( count == 2 );
        REQUIRE( has_en );
        REQUIRE( has_fr );
    }
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
